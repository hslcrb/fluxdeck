package main

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"fmt"
	"github.com/mewkiz/flac"
	"io"
	"math/rand/v2"
	"os"
	"testing"
)

func TestLossless(t *testing.T) {
	dir := t.TempDir()
	if d := os.Getenv("FLUX_TEST_DIR"); d != "" {
		dir = d
	}
	r, e := create(dir)
	if e != nil {
		t.Fatal(e)
	}
	var pcm []byte
	rng := rand.New(rand.NewPCG(7, 3))
	for i := 0; i < 130*block+1; i++ {
		x := uint16(i % 530)
		if i < block {
			x = 0
		} else if i < 2*block {
			x = uint16(rng.Uint32())
		}
		pcm = binary.LittleEndian.AppendUint16(pcm, x)
	}
	for p := pcm; len(p) > 0; {
		n := min(960, len(p))
		if e = r.write(p[:n]); e != nil {
			t.Fatal(e)
		}
		p = p[n:]
	}
	if e = r.finish(); e != nil {
		t.Fatal(e)
	}
	s, e := flac.Open(r.f.Name())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if s.Info.MD5sum != md5.Sum(pcm) || s.Info.NSamples != uint64(len(pcm)/2) || s.Info.SampleRate != rate {
		t.Fatal("metadata")
	}
	var out []byte
	for {
		f, e := s.ParseNext()
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		for _, x := range f.Subframes[0].Samples {
			out = binary.LittleEndian.AppendUint16(out, uint16(x))
		}
	}
	if !bytes.Equal(out, pcm) {
		t.Fatal("samples changed")
	}
	if os.Getenv("FLUX_TEST_DIR") != "" {
		if e = os.WriteFile(dir+"/input.raw", pcm, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func TestNames(t *testing.T) {
	dir := t.TempDir()
	a, e := create(dir)
	if e != nil {
		t.Fatal(e)
	}
	b, e := create(dir)
	if e != nil {
		t.Fatal(e)
	}
	if a.f.Name() == b.f.Name() {
		t.Fatal("collision")
	}
	if a.finish() == nil || b.finish() == nil {
		t.Fatal("empty take")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatal("empty files remain")
	}
}
func TestNumbers(t *testing.T) {
	for i, w := range map[uint64]int{127: 1, 128: 2, 2047: 2, 2048: 3, 65535: 3, 65536: 4, 1 << 21: 5} {
		if len(number(i)) != w {
			t.Fatal(i)
		}
	}
}

func TestFormats(t *testing.T) {
	for _, f := range []format{{1, 16}, {2, 16}, {1, 24}, {2, 24}} {
		dir := t.TempDir()
		if d := os.Getenv("CHECK_PCM"); d != "" {
			dir = d + "/" + fmt.Sprint(f.channels, "-", f.depth)
		}
		r, e := newRecording(dir, f)
		if e != nil {
			t.Fatal(e)
		}
		var pcm []byte
		rng := rand.New(rand.NewPCG(7, 4))
		for i := 0; i < 4*block+19; i++ {
			for ch := 0; ch < f.channels; ch++ {
				v := int32((i%321)-160) * int32(ch*3+1)
				switch i / block {
				case 0:
					v = 0
				case 1:
					v = int32(rng.Uint32())
				case 2:
					v *= 27111
				}
				for b := 0; b < f.depth/8; b++ {
					pcm = append(pcm, byte(v>>(8*b)))
				}
			}
		}
		if e = r.write(pcm); e != nil {
			t.Fatal(e)
		}
		if e = r.finish(); e != nil {
			t.Fatal(e)
		}
		if os.Getenv("CHECK_PCM") != "" {
			if e = os.WriteFile(dir+"/pcm", pcm, 0600); e != nil {
				t.Fatal(e)
			}
		}
		s, e := flac.Open(r.f.Name())
		if e != nil {
			t.Fatal(e)
		}
		var decoded []byte
		for {
			frame, e := s.ParseNext()
			if e == io.EOF {
				break
			}
			if e != nil {
				t.Fatal(f, e)
			}
			for i := 0; i < int(frame.BlockSize); i++ {
				for _, ch := range frame.Subframes {
					for b := 0; b < f.depth/8; b++ {
						decoded = append(decoded, byte(ch.Samples[i]>>(8*b)))
					}
				}
			}
		}
		s.Close()
		if !bytes.Equal(pcm, decoded) || s.Info.MD5sum != md5.Sum(pcm) {
			t.Fatal(f)
		}
	}
}
