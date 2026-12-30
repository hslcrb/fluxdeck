package main

import (
	"crypto/md5"
	"encoding/binary"
	"errors"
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

// FLAC fixed-block stream, interleaved signed 16/24-bit little-endian input.
type format struct{ channels, depth int }

func (f format) stride() int { return f.channels * f.depth / 8 }

type recording struct {
	format
	f       *os.File
	samples uint64
	sum     hash.Hash
	pending []byte
}

func create(dir string) (*recording, error) { return newRecording(dir, format{1, 16}) }
func newRecording(dir string, fmtIn format) (*recording, error) {
	out, e := openGroup(dir, fmtIn, false, time.Now())
	return out[0], e
}

// Reserve a common basename for the entire take before starting the devices.
func openGroup(dir string, f format, split bool, now time.Time) ([3]*recording, error) {
	var empty [3]*recording
	if (f.channels != 1 && f.channels != 2) || (f.depth != 16 && f.depth != 24) {
		return empty, fmt.Errorf("invalid format")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return empty, err
	}
	suffixes := []string{""}
	if split {
		suffixes = []string{"-mix", "-mic", "-system"}
	}
	prefix := now.Format("Fluxdeck-20060102-150405")
	for i := 0; ; i++ {
		base := prefix
		if i > 0 {
			base += fmt.Sprintf("-%02d", i)
		}
		var out [3]*recording
		var err error
		for j, suffix := range suffixes {
			path := filepath.Join(dir, base+suffix+".flac")
			var file *os.File
			file, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				break
			}
			out[j] = &recording{format: f, f: file, sum: md5.New()}
			if err = out[j].header(false); err != nil {
				break
			}
		}
		if err == nil {
			return out, nil
		}
		var cleanup error
		for _, r := range out {
			if r != nil {
				cleanup = errors.Join(cleanup, r.f.Close(), os.Remove(r.f.Name()))
			}
		}
		if cleanup != nil || !os.IsExist(err) {
			return empty, errors.Join(err, cleanup)
		}
	}
}
func (r *recording) header(final bool) error {
	var b [42]byte
	copy(b[:], "fLaC")
	b[4] = 0x80
	b[7] = 34
	binary.BigEndian.PutUint16(b[8:], block)
	binary.BigEndian.PutUint16(b[10:], block)
	binary.BigEndian.PutUint64(b[18:], rate<<44|uint64(r.channels-1)<<41|uint64(r.depth-1)<<36|r.samples)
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
	for len(r.pending) >= r.stride()*block {
		if e := r.frame(r.pending[:r.stride()*block]); e != nil {
			r.pending = nil
			return e
		}
		r.pending = r.pending[r.stride()*block:]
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
	n := len(p) / r.stride()
	if n == 0 || len(p)%r.stride() != 0 || r.samples+uint64(n) >= 1<<36 {
		return fmt.Errorf("invalid FLAC frame or recording limit reached")
	}
	b := append([]byte{0xff, 0xf8, 0x7a, byte((r.channels-1)<<4 | r.depth/2)}, number(r.samples/block)...)
	b = binary.BigEndian.AppendUint16(b, uint16(n-1))
	b = append(b, byte(crc(b, 8, 7)))
	w := bitstream{data: b}
	for ch := 0; ch < r.channels; ch++ {
		var samples [block]int32
		for i := 0; i < n; i++ {
			off := i*r.stride() + ch*r.depth/8
			v := int32(binary.LittleEndian.Uint16(p[off:]))
			if r.depth == 24 {
				v |= int32(int8(p[off+2])) << 16
			} else {
				v = int32(int16(v))
			}
			samples[i] = v
		}
		w.channel(samples[:n], r.depth)
	}
	b = w.data
	b = binary.BigEndian.AppendUint16(b, crc(b, 16, 0x8005))
	if _, e := r.f.Write(b); e != nil {
		return e
	}
	r.sum.Write(p)
	r.samples += uint64(n)
	return nil
}

// FLAC only pads after the last channel, never between subframes.
type bitstream struct {
	data []byte
	used int
}

func (w *bitstream) put(v uint32, n int) {
	for n > 0 {
		if w.used == 0 {
			w.data = append(w.data, 0)
		}
		take := min(n, 8-w.used)
		n -= take
		w.data[len(w.data)-1] |= byte(v>>n&((1<<take)-1)) << (8 - w.used - take)
		w.used = (w.used + take) % 8
	}
}
func (w *bitstream) channel(x []int32, depth int) {
	var residual [block]uint32
	var total uint64
	for i := 1; i < len(x); i++ {
		d := x[i] - x[i-1]
		residual[i] = uint32(d<<1 ^ d>>31)
		total += uint64(residual[i])
	}
	if total == 0 {
		w.put(0, 8)
		w.put(uint32(x[0]), depth)
		return
	}
	// Rice2 allows larger residuals for 24-bit sources.
	k := min(30, max(0, bits.Len64(total/uint64(len(x)-1))-1))
	cost := depth + 11 + (len(x)-1)*(k+1)
	for _, v := range residual[1:len(x)] {
		cost += int(v >> k)
	}
	if cost >= len(x)*depth {
		w.put(2, 8)
		for _, v := range x {
			w.put(uint32(v), depth)
		}
		return
	}
	w.put(0x12, 8)
	w.put(uint32(x[0]), depth)
	w.put(1, 2)
	w.put(0, 4)
	w.put(uint32(k), 5)
	for _, v := range residual[1:len(x)] {
		w.put(0, int(v>>k))
		w.put(1, 1)
		w.put(v, k)
	}
}
