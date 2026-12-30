package main

import (
	"github.com/gdamore/tcell/v2"
	"github.com/gen2brain/malgo"
	"os"
	"path/filepath"
	"testing"
)

func TestRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "settings.json")
	a := app{opt: defaultSettings(), dir: dir}
	var first, second malgo.DeviceInfo
	first.ID[0] = 1
	second.ID[0] = 2
	a.restoreMic([]malgo.DeviceInfo{first, second})
	a.configure(malgo.Context{}, tcell.NewEventKey(tcell.KeyDown, 0, 0))
	for _, r := range "btcm" {
		a.configure(malgo.Context{}, tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	a.opt.mix = [2]int{0, 180}
	a.opt.solo = [2]int{85, 200}
	w := newSaver(path)
	for i := 0; i <= 85; i++ {
		a.opt.solo[0] = i
		w.submit(a.snapshot())
	}
	if e := w.close(); e != nil {
		t.Fatal(e)
	}
	b := app{opt: defaultSettings()}
	if e := b.load(path); e != nil {
		t.Fatal(e)
	}
	b.restoreMic([]malgo.DeviceInfo{second})
	if b.opt.mic != nil || b.snapshot() != a.snapshot() {
		t.Fatal("missing mic lost settings")
	}
	b.restoreMic([]malgo.DeviceInfo{second, first})
	if b.mic != 2 || b.opt.mic == nil || *b.opt.mic != first.ID || b.snapshot() != a.snapshot() {
		t.Fatal("wrong device after reorder")
	}
	b.configure(malgo.Context{}, tcell.NewEventKey(tcell.KeyDown, 0, 0))
	if b.preferred != "" || b.opt.mic != nil {
		t.Fatal("Auto not restored")
	}
}
func TestFolderEditor(t *testing.T) {
	root := t.TempDir()
	a := app{dir: root, opt: defaultSettings()}
	open := func() { a.configure(malgo.Context{}, tcell.NewEventKey(tcell.KeyRune, 'd', 0)) }
	key := func(k tcell.Key) { a.editFolder(tcell.NewEventKey(k, 0, 0)) }
	paste := func(s string) {
		a.pasting = true
		for _, r := range s {
			a.editFolder(tcell.NewEventKey(tcell.KeyRune, r, 0))
		}
		key(tcell.KeyEnter)
		a.pasting = false
	}
	open()
	paste("oops")
	key(tcell.KeyEscape)
	if a.dir != root || a.editor != nil {
		t.Fatal("cancel")
	}
	path := filepath.Join(root, "새 폴더", "qrs 123")
	open()
	paste("\"" + path + "\"")
	if a.dir != root {
		t.Fatal("paste submitted before Enter")
	}
	key(tcell.KeyEnter)
	if a.editor != nil || a.dir != path {
		t.Fatal("folder", a.editor)
	}
	if entries, e := os.ReadDir(path); e != nil || len(entries) != 0 {
		t.Fatal("temp file", e)
	}
	block := filepath.Join(root, "file")
	if err := os.WriteFile(block, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	open()
	paste(block)
	key(tcell.KeyEnter)
	if a.dir != path || a.editor == nil || a.editor.warning == "" {
		t.Fatal("invalid folder accepted")
	}
	key(tcell.KeyEscape)
	a.current = &take{}
	open()
	if a.editor != nil {
		t.Fatal("folder changed during recording")
	}
}
func TestBrokenSettings(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "settings.json")
	if e := os.WriteFile(path, []byte(`{"bits":15,"mode":999}`), 0600); e != nil {
		t.Fatal(e)
	}
	a := app{dir: root, opt: defaultSettings()}
	orig := a.snapshot()
	if a.load(path) == nil || a.snapshot() != orig {
		t.Fatal("invalid settings")
	}
	if files, _ := filepath.Glob(path + ".invalid-*"); len(files) != 1 {
		t.Fatal("backup missing")
	}
}
