package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

func checkFolder(input string) (string, error) {
	path := strings.Trim(strings.TrimSpace(input), "\"")
	if path == "" {
		return "", errors.New("enter a folder path")
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			path = home
		} else {
			path = filepath.Join(home, path[2:])
		}
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(path, 0755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(path, ".fluxdeck-check-*")
	if err != nil {
		return "", err
	}
	if err = f.Close(); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	if err = os.Remove(f.Name()); err != nil {
		return "", err
	}
	return path, nil
}

type folderEditor struct {
	text     []rune
	cursor   int
	selected bool
	warning  string
}

func (a *app) editFolder(k *tcell.EventKey) {
	e := a.editor
	if a.pasting && k.Key() != tcell.KeyRune {
		return
	}
	if e.selected {
		switch k.Key() {
		case tcell.KeyRune, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete:
			e.text = nil
			e.cursor = 0
		}
		e.selected = false
	}
	e.warning = ""
	switch k.Key() {
	case tcell.KeyEscape:
		a.editor = nil
	case tcell.KeyEnter:
		path, err := checkFolder(string(e.text))
		if err != nil {
			e.warning = err.Error()
			return
		}
		a.dir = path
		a.editor = nil
		a.failed = false
		a.message = "Recording folder updated"
	case tcell.KeyCtrlU:
		e.text = nil
		e.cursor = 0
	case tcell.KeyCtrlA:
		e.selected = true
	case tcell.KeyHome:
		e.cursor = 0
	case tcell.KeyEnd:
		e.cursor = len(e.text)
	case tcell.KeyLeft:
		e.cursor = max(0, e.cursor-1)
	case tcell.KeyRight:
		e.cursor = min(len(e.text), e.cursor+1)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if e.cursor > 0 {
			e.cursor--
			e.text = append(e.text[:e.cursor], e.text[e.cursor+1:]...)
		}
	case tcell.KeyDelete:
		if e.cursor < len(e.text) {
			e.text = append(e.text[:e.cursor], e.text[e.cursor+1:]...)
		}
	case tcell.KeyRune:
		if r := k.Rune(); !unicode.IsControl(r) {
			e.text = append(e.text, 0)
			copy(e.text[e.cursor+1:], e.text[e.cursor:])
			e.text[e.cursor] = r
			e.cursor++
		}
	}
}
func (e *folderEditor) draw(s tcell.Screen, line func(int, int32, string)) {
	w, h := s.Size()
	y := max(0, h/2-3)
	line(y, 0x8affe0, "D  /  RECORDING FOLDER")
	start := e.cursor
	col := 2
	for start > 0 {
		width := runewidth.RuneWidth(e.text[start-1])
		if col+width >= w-3 {
			break
		}
		col += width
		start--
	}
	line(y+2, 0xf3f5fa, string(e.text[start:]))
	s.ShowCursor(col, y+2)
	hint := "←→ Edit   Ctrl+U Clear"
	if e.selected {
		hint = "Type or paste to replace · ←→ Edit"
	}
	line(y+4, 0x97a2b1, hint)
	line(y+5, 0x97a2b1, "Enter Create & use   Esc Cancel")
	if e.warning != "" {
		line(y+7, 0xff7669, tailText(e.warning, w-4))
	}
	s.Show()
}

func tailText(s string, w int) string {
	if runewidth.StringWidth(s) <= w {
		return s
	}
	return runewidth.TruncateLeft(s, runewidth.StringWidth(s)-w+1, "…")
}
