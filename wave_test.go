package main

import (
	"github.com/gdamore/tcell/v2"
	"github.com/gen2brain/malgo"
	"testing"
)

func TestPanel(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if e := s.Init(); e != nil {
		t.Fatal(e)
	}
	defer s.Fini()
	s.SetSize(86, 27)
	a := app{opt: settings{format: format{2, 24}}, mics: make([]malgo.DeviceInfo, 2)}
	a.draw(s)
	before, _, style, _ := s.GetContent(10, 14)
	a.phase = 2
	a.draw(s)
	after, _, next, _ := s.GetContent(10, 14)
	if before == after && style == next {
		t.Fatal("static wave")
	}
	press := func(key tcell.Key, r rune) { a.configure(malgo.Context{}, tcell.NewEventKey(key, r, 0)) }
	press(tcell.KeyRune, 'm')
	press(tcell.KeyRune, 'm')
	if a.opt.mode != system {
		t.Fatal("system")
	}
	press(tcell.KeyDown, 0)
	if a.opt.mic != &a.mics[0].ID || a.opt.mode != both {
		t.Fatal("mic selection")
	}
	press(tcell.KeyUp, 0)
	press(tcell.KeyRune, 'c')
	press(tcell.KeyRune, 'b')
	if a.opt.mic != nil || a.opt.format != (format{1, 16}) {
		t.Fatal("configuration")
	}
	a.current = &take{}
	press(tcell.KeyRune, 'b')
	if a.opt.depth != 16 {
		t.Fatal("changed during capture")
	}
}
