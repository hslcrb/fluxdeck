package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAudio(t *testing.T) {
	d, e := openTrack("testdata/tone.flac")
	if e != nil {
		t.Fatal(e)
	}
	defer d.file.Close()
	b := make([][2]float64, 480)
	d.Stream(b)
	if d.peak <= 0 || d.file.Len() != 44100 {
		t.Fatal("decode")
	}
	d.paused = true
	p := d.file.Position()
	d.Stream(b)
	if p != d.file.Position() || b[10][0] != 0 {
		t.Fatal("pause")
	}
	if e = d.seek(-5); e != nil || d.file.Position() != 0 {
		t.Fatal("seek", e)
	}
	d.paused = false
	d.volume = 0
	for range 110 {
		d.Stream(b)
	}
	if !d.done || d.peak != 0 || d.Err() != nil {
		t.Fatal("mute/end", d.Err())
	}
}
func TestLibrary(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"A.FLAC", "b.mp3", "c.WaV", "cover.jpg"} {
		if e := os.WriteFile(filepath.Join(root, n), nil, 0600); e != nil {
			t.Fatal(e)
		}
	}
	for all, want := range map[bool]int{false: 1, true: 3} {
		f, e := library(root, all)
		if e != nil || len(f) != want {
			t.Fatal(f, e)
		}
	}
}
