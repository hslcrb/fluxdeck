package main

import (
	"fmt"
	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/wav"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
)

func library(root string, all bool) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return nil
		}
		if d.Type().IsRegular() {
			ext := strings.ToLower(filepath.Ext(path))
			if ext == ".flac" || all && (ext == ".mp3" || ext == ".wav") {
				paths = append(paths, path)
			}
		}
		return nil
	})
	return paths, err
}

const output beep.SampleRate = 48000

// The audio thread owns Stream. The UI accesses mutable fields under speaker.Lock.
type deck struct {
	file         beep.StreamSeekCloser
	format       beep.Format
	src          beep.Streamer
	paused, done bool
	volume       int
	peak         float64
}

func openTrack(path string) (*deck, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	var s beep.StreamSeekCloser
	var format beep.Format
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3":
		s, format, e = mp3.Decode(f)
	case ".wav":
		s, format, e = wav.Decode(f)
	default:
		s, format, e = flac.Decode(f)
	}
	if e != nil {
		f.Close()
		return nil, e
	}
	if format.NumChannels > 2 || format.SampleRate <= 0 {
		s.Close()
		return nil, fmt.Errorf("unsupported channel count or sample rate")
	}
	d := &deck{file: s, format: format, volume: 80}
	d.reset()
	return d, nil
}
func (d *deck) reset() {
	d.src = d.file
	if d.format.SampleRate != output {
		d.src = beep.Resample(4, d.format.SampleRate, output, d.file)
	}
	d.done = false
	d.peak = 0
}
func (d *deck) seek(seconds int) error {
	if d.file.Len() <= 0 {
		return fmt.Errorf("unknown duration")
	}
	pos := min(d.file.Len()-1, max(0, d.file.Position()+seconds*int(d.format.SampleRate)))
	if err := d.file.Seek(pos); err != nil {
		return err
	}
	d.reset()
	return nil
}
func (d *deck) Stream(buf [][2]float64) (int, bool) {
	clear(buf)
	if d.paused || d.done {
		return len(buf), true
	}
	n, ok := d.src.Stream(buf)
	d.done = !ok
	for i := 0; i < n; i++ {
		for j := range buf[i] {
			buf[i][j] *= float64(d.volume) / 100
			d.peak = max(d.peak, math.Abs(buf[i][j]))
		}
	}
	return len(buf), true
}
func (d *deck) Err() error { return d.file.Err() }
