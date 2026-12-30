package main

import (
	"bytes"
	"github.com/gdamore/tcell/v2"
	"github.com/gen2brain/malgo"
	"github.com/mewkiz/flac"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func readTrack(t *testing.T, r *recording) []int32 {
	t.Helper()
	s, e := flac.Open(r.f.Name())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	var samples []int32
	for {
		b, e := s.ParseNext()
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		for i := 0; i < int(b.BlockSize); i++ {
			for _, ch := range b.Subframes {
				samples = append(samples, ch.Samples[i])
			}
		}
	}
	if uint64(len(samples)/r.channels) != s.Info.NSamples {
		t.Fatal("length")
	}
	return samples
}
func TestThreeFiles(t *testing.T) {
	for _, f := range []format{{1, 16}, {2, 16}, {1, 24}, {2, 24}} {
		dir := t.TempDir()
		if root := os.Getenv("VERIFY_MIX"); root != "" && f == (format{2, 24}) {
			dir = root
		}
		group, e := openGroup(dir, f, true, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		m := take{rec: group[0], stems: [2]*recording{group[1], group[2]}, gain: [2]float64{1, .25}}
		for range 5000 {
			m.tracks[0].frames = append(m.tracks[0].frames, stereo{.5, .5})
		}
		for range 4500 {
			m.tracks[1].frames = append(m.tracks[1].frames, stereo{.25, .25})
		}
		if e = m.render(3200); e != nil {
			t.Fatal(e)
		}
		m.setVolume(0, 0)
		if e = m.render(1800); e != nil {
			t.Fatal(e)
		}
		if e = m.finishFiles(); e != nil {
			t.Fatal(e)
		}
		mix, mic, sys := readTrack(t, group[0]), readTrack(t, group[1]), readTrack(t, group[2])
		if len(mix) != 5000*f.channels || len(mic) != len(mix) || len(sys) != len(mix) {
			t.Fatal("alignment")
		}
		scale := int32(1) << (f.depth - 1)
		for i := range mix {
			frame := i / f.channels
			if mic[i] != scale/2 {
				t.Fatal("mic changed after mute")
			}
			want := scale / 4
			if frame >= 4500 {
				want = 0
			}
			if sys[i] != want {
				t.Fatal("gap")
			}
			if frame < 3200 && mix[i] != scale/2+want/4 || frame >= 3440 && mix[i] != want/4 {
				t.Fatal(f, frame, mix[i])
			}
		}
	}
}
func TestGroupCollision(t *testing.T) {
	dir := t.TempDir()
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	base := filepath.Join(dir, "Fluxdeck-20260102-030405")
	if e := os.WriteFile(base+"-system.flac", []byte("old"), 0600); e != nil {
		t.Fatal(e)
	}
	g, e := openGroup(dir, format{2, 24}, true, when)
	if e != nil {
		t.Fatal(e)
	}
	for i, suffix := range []string{"mix", "mic", "system"} {
		if g[i].f.Name() != base+"-01-"+suffix+".flac" {
			t.Fatal(g[i].f.Name())
		}
		g[i].finish()
	}
	files, _ := os.ReadDir(dir)
	b, _ := os.ReadFile(base + "-system.flac")
	if len(files) != 1 || !bytes.Equal(b, []byte("old")) {
		t.Fatal("old file or leftovers")
	}
}
func TestClip(t *testing.T) {
	m := take{rec: &recording{format: format{2, 16}}, gain: [2]float64{2, 1}}
	m.tracks[0].frames = []stereo{{1, -1}}
	if e := m.render(1); e != nil {
		t.Fatal(e)
	}
	if m.clipUntil.IsZero() || !bytes.Equal(m.rec.pending, []byte{255, 127, 0, 128}) {
		t.Fatal("clip")
	}
}
func TestLiveControls(t *testing.T) {
	a := app{opt: defaultSettings()}
	press := func(k rune) { a.configure(malgo.Context{}, tcell.NewEventKey(tcell.KeyRune, k, 0)) }
	press('t')
	if !a.opt.split {
		t.Fatal("split off")
	}
	a.current = &take{}
	for range 45 {
		press('2')
		press('3')
	}
	press('t')
	if !a.opt.split || a.current.target != ([2]float64{2, 0}) {
		t.Fatal(a.opt)
	}
	press('1')
	press('4')
	if a.opt.mix != ([2]int{195, 5}) {
		t.Fatal(a.opt)
	}
	a.current = nil
	press('m')
	if *a.opt.gains() != ([2]int{100, 100}) {
		t.Fatal("solo")
	}
}
