package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gen2brain/malgo"
)

// Store only user choices. Device pointers and enumeration indexes are transient.
type preferences struct {
	Folder     string `json:"folder"`
	Microphone string `json:"microphone_id"`
	Output     string `json:"output_id,omitempty"`
	Mode       int    `json:"mode"`
	Channels   int    `json:"channels"`
	Depth      int    `json:"bits"`
	Split      bool   `json:"separate_files"`
	Mix        [2]int `json:"mix_percent"`
	Solo       [2]int `json:"solo_percent"`
}

func (a *app) snapshot() preferences {
	o := a.opt
	return preferences{a.dir, a.preferred, a.preferredOutput, o.mode, o.channels, o.depth, o.split, o.mix, o.solo}
}
func (p preferences) valid() bool {
	if !filepath.IsAbs(p.Folder) || p.Mode < 0 || p.Mode >= len(modes) || (p.Channels != 1 && p.Channels != 2) || (p.Depth != 16 && p.Depth != 24) {
		return false
	}
	for _, g := range [][2]int{p.Mix, p.Solo} {
		for _, v := range g {
			if v < 0 || v > 200 {
				return false
			}
		}
	}
	return true
}
func (a *app) load(path string) error {
	b, e := os.ReadFile(path)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	p := a.snapshot()
	if json.Unmarshal(b, &p) != nil || !p.valid() {
		backup := path + time.Now().Format(".invalid-20060102-150405.000000000")
		if e := os.Rename(path, backup); e != nil {
			return e
		}
		return errors.New("invalid settings backed up · using defaults")
	}
	a.dir = p.Folder
	a.preferred = p.Microphone
	a.preferredOutput = p.Output
	a.opt = settings{format: format{p.Channels, p.Depth}, mode: p.Mode, split: p.Split, mix: p.Mix, solo: p.Solo}
	return nil
}

func (p preferences) save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	err = enc.Encode(p)
	if err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// The audio/render loop never waits on a settings write. Coalesce repeated
// keypresses and flush the final snapshot on shutdown.
type saver struct {
	pending chan preferences
	status  chan error
	done    chan error
}

func newSaver(path string) *saver {
	w := &saver{make(chan preferences, 1), make(chan error, 1), make(chan error, 1)}
	go func() {
		var last error
		for p := range w.pending {
			last = p.save(path)
			select {
			case <-w.status:
			default:
			}
			w.status <- last
		}
		w.done <- last
	}()
	return w
}
func (w *saver) submit(p preferences) {
	select {
	case <-w.pending:
	default:
	}
	w.pending <- p
}
func (w *saver) close() error { close(w.pending); return <-w.done }

func (a *app) restoreMic(list []malgo.DeviceInfo) {
	a.mics = list
	a.mic = 0
	a.opt.mic = nil
	a.message = fmt.Sprintf("%d microphones · Auto selected", len(list))
	if a.preferred == "" {
		return
	}
	for i := range list {
		if list[i].ID.String() == a.preferred {
			a.mic = i + 1
			a.opt.mic = &list[i].ID
			a.message = "Saved microphone selected"
			return
		}
	}
	a.message = "Saved mic unavailable · Auto · F5 retry"
}

func (a *app) restoreOutput(list []malgo.DeviceInfo) {
	a.outputs = list
	a.output = 0
	a.opt.output = nil
	if a.preferredOutput == "" {
		return
	}
	for i := range list {
		if list[i].ID.String() == a.preferredOutput {
			a.output = i + 1
			a.opt.output = &list[i].ID
			return
		}
	}
	a.message = "Saved output offline · Auto · F5 retry"
}
