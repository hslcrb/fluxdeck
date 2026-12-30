package main

import (
	"crypto/md5"
	"encoding/binary"
	"fmt"
	"hash"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"time"
)

const rate = 48000
const block = 4096

// FLAC fixed-block stream, mono signed 16-bit little-endian input.
type recording struct {
	f       *os.File
	samples uint64
	sum     hash.Hash
	pending []byte
}

func create(dir string) (*recording, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	prefix := time.Now().Format("Fluxdeck-20060102-150405")
	for i := 0; ; i++ {
		name := prefix
		if i > 0 {
			name += fmt.Sprintf("-%02d", i)
		}
		f, e := os.OpenFile(filepath.Join(dir, name+".flac"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if os.IsExist(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		r := &recording{f: f, sum: md5.New()}
		if e = r.header(false); e != nil {
			f.Close()
			os.Remove(f.Name())
			return nil, e
		}
		return r, nil
	}
}
func (r *recording) header(final bool) error {
	var b [42]byte
	copy(b[:], "fLaC")
	b[4] = 0x80
	b[7] = 34
	binary.BigEndian.PutUint16(b[8:], block)
	binary.BigEndian.PutUint16(b[10:], block)
	binary.BigEndian.PutUint64(b[18:], rate<<44|15<<36|r.samples)
	if final {
		copy(b[26:], r.sum.Sum(nil))
	}
	_, e := r.f.WriteAt(b[:], 0)
	if e == nil && !final {
		_, e = r.f.Seek(42, io.SeekStart)
	}
	return e
}
func (r *recording) write(p []byte) error {
	r.pending = append(r.pending, p...)
	for len(r.pending) >= 2*block {
		if e := r.frame(r.pending[:2*block]); e != nil {
			r.pending = nil
			return e
		}
		r.pending = r.pending[2*block:]
	}
	return nil
}
func (r *recording) finish() error {
	var e error
	if len(r.pending) > 0 {
		e = r.frame(r.pending)
	}
	if r.samples == 0 {
		r.f.Close()
		os.Remove(r.f.Name())
		if e == nil {
			e = fmt.Errorf("no samples received")
		}
		return e
	}
	if err := r.header(true); e == nil {
		e = err
	}
	if err := r.f.Close(); e == nil {
		e = err
	}
	return e
}

// FLAC uses UTF-8-style frame numbers, including five and six byte forms.
func number(n uint64) []byte {
	if n < 128 {
		return []byte{byte(n)}
	}
	size := (bits.Len64(n) - 1 + 4) / 5
	if size < 2 {
		size = 2
	}
	b := make([]byte, size)
	for j := size - 1; j > 0; j-- {
		b[j] = 128 | byte(n&63)
		n >>= 6
	}
	b[0] = byte(256-(int(256)>>size)) | byte(n)
	return b
}
func crc(data []byte, width uint, poly uint16) uint16 {
	var v uint16
	for _, x := range data {
		v ^= uint16(x) << (width - 8)
		for range 8 {
			if v&(1<<(width-1)) != 0 {
				v = v<<1 ^ poly
			} else {
				v <<= 1
			}
		}
	}
	return v
}
func (r *recording) frame(p []byte) error {
	n := len(p) / 2
	if n == 0 || len(p)%2 != 0 || r.samples+uint64(n) >= 1<<36 {
		return fmt.Errorf("invalid FLAC frame or recording limit reached")
	}
	b := append([]byte{0xff, 0xf8, 0x7a, 0x08}, number(r.samples/block)...)
	b = binary.BigEndian.AppendUint16(b, uint16(n-1))
	b = append(b, byte(crc(b, 8, 7)))
	b = compress(b, p)
	b = binary.BigEndian.AppendUint16(b, crc(b, 16, 0x8005))
	if _, e := r.f.Write(b); e != nil {
		return e
	}
	r.sum.Write(p)
	r.samples += uint64(n)
	return nil
}

// First-order fixed predictor with a single Rice partition. Switch to
// verbatim PCM when prediction would increase the encoded size.
func compress(b, p []byte) []byte {
	n := len(p) / 2
	prev := int32(int16(binary.LittleEndian.Uint16(p)))
	var residual [block]uint32
	var total uint64
	for i := 1; i < n; i++ {
		x := int32(int16(binary.LittleEndian.Uint16(p[2*i:])))
		d := x - prev
		prev = x
		residual[i] = uint32((d << 1) ^ (d >> 31))
		total += uint64(residual[i])
	}
	if total == 0 {
		return append(b, 0, p[1], p[0])
	}
	k := min(14, max(0, bits.Len64(total/uint64(n-1))-1))
	cost := 26 + (n-1)*(k+1)
	for _, v := range residual[1:n] {
		cost += int(v >> k)
	}
	if cost >= 16*n {
		b = append(b, 2)
		for i := 0; i < len(p); i += 2 {
			b = append(b, p[i+1], p[i])
		}
		return b
	}
	b = append(b, 0x12, p[1], p[0])
	start := len(b)
	b = append(b, make([]byte, (cost-16+7)/8)...)
	pos := 0
	put := func(v uint32, count int) {
		for j := count - 1; j >= 0; j-- {
			b[start+pos/8] |= byte(v>>j&1) << (7 - pos%8)
			pos++
		}
	}
	put(uint32(k), 10)
	for _, v := range residual[1:n] {
		pos += int(v >> k)
		put(1, 1)
		put(v, k)
	}
	return b
}
