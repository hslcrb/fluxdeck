package main

import (
	"errors"
	"flag"
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/gen2brain/malgo"
	"github.com/mattn/go-runewidth"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const version = "0.5.0"

type app struct {
	preferred          string
	editor             *folderEditor
	pasting            bool
	notice             string
	dir, message, last string
	current            *take
	history            []float64
	opt                settings
	mics               []malgo.DeviceInfo
	mic                int
	phase              float64
	failed             bool
}

func (a *app) stop(cause error) {
	if a.current == nil {
		return
	}
	t := a.current
	a.current = nil
	err := errors.Join(cause, t.save())
	a.failed = err != nil
	a.last = filepath.Base(t.rec.f.Name())
	if err != nil {
		a.message = "Check file: " + err.Error()
		if t.rec.samples == 0 {
			a.last = ""
		}
	} else {
		a.message = "Saved  /  " + a.last
		if t.stems[0] != nil {
			a.message = "Saved 3 FLAC · " + a.last
		}
	}
}
func (a *app) draw(s tcell.Screen) {
	w, h := s.Size()
	base := tcell.StyleDefault.Background(tcell.NewHexColor(0x101216))
	s.SetStyle(base)
	s.Clear()
	const (
		mint  = 0x8affe0
		white = 0xf3f5fa
		gray  = 0x97a2b1
		red   = 0xff7669
	)
	line := func(y int, color int32, str string) {
		x := 2
		for _, r := range str {
			width := runewidth.RuneWidth(r)
			if width < 1 {
				continue
			}
			if x+width > w-1 {
				break
			}
			s.SetContent(x, y, r, nil, base.Foreground(tcell.NewHexColor(color)))
			x += width
		}
	}
	s.HideCursor()
	if a.editor != nil {
		a.editor.draw(s, line)
		return
	}
	status := "○ READY"
	c := int32(mint)
	var count uint64
	var levels [2]float64
	if t := a.current; t != nil {
		status = "● REC"
		c = red
		if t.paused {
			status = "Ⅱ PAUSED"
			c = 0xffc56b
		}
		count = t.rec.samples + uint64(len(t.rec.pending)/t.rec.stride())
		levels = t.levels
	}
	timer := fmt.Sprintf("%02d:%02d:%02d.%d", count/rate/3600, count/rate/60%60, count/rate%60, count*10/rate%10)
	if w < 46 || h < 19 {
		line(0, c, status+" "+timer)
		line(1, white, "R Rec  S Save  Q Quit")
		line(2, gray, "Resize to 46 x 19")
		line(3, mint, modes[a.opt.mode])
		line(4, red, a.message)
		s.Show()
		return
	}
	line(0, mint, "▂▅█▃  FLUXDECK   /   RECORDER  "+version)
	line(2, c, status+"   "+timer+"   "+modes[a.opt.mode])
	name := "Auto · Windows default"
	if a.mic > 0 {
		name = a.mics[a.mic-1].Name()
	}
	if a.mic == 0 && a.preferred != "" {
		name = "Auto · saved mic offline · F5 retry"
	}
	if a.opt.mode == system {
		name = "Off"
	}
	line(3, white, "MIC  "+name)
	line(4, gray, fmt.Sprintf("FLAC   48 kHz   %d bit   %s", a.opt.depth, []string{"", "Mono", "Stereo"}[a.opt.channels]))
	for j, label := range []string{"MIC", "SYS"} {
		level := levels[j]
		bars := w - 32
		db := 20 * math.Log10(max(0.000001, level))
		fill := max(0, min(bars, int((60+db)*float64(bars)/60)))
		col := int32(mint)
		if j == 1 {
			col = 0x92baff
		}
		if level >= 0.999 {
			col = red
		}
		reading := fmt.Sprintf("%6.1f dBFS", db)
		if level == 0 {
			reading = "    −∞ dBFS"
		}
		key := []string{"1/2", "3/4"}[j]
		if (j == 0 && a.opt.mode == system) || (j == 1 && a.opt.mode == microphone) {
			line(6+j, gray, label+"  OFF")
			continue
		}
		line(6+j, col, fmt.Sprintf("%s %3d%% %s  ", label, a.opt.gains()[j], key)+strings.Repeat("━", fill)+strings.Repeat("·", bars-fill)+" "+reading)
	}
	if a.opt.mode == both {
		text := "MIX only"
		if a.opt.split {
			text = "MIX + MIC + SYS · raw even when muted"
		}
		line(5, mint, text)
	}
	if a.current != nil && time.Now().Before(a.current.clipUntil) {
		line(8, red, "CLIP · Lower volume")
	}
	a.wave(s, base, w-4, 9, h-15)
	line(h-6, gray, tailText(a.dir, w-4))
	col := int32(mint)
	if a.failed {
		col = red
	}
	line(h-5, col, a.message)
	if a.notice != "" {
		line(1, red, a.notice)
	}
	line(h-4, gray, "1/2 Mic −/+   3/4 System −/+   5% steps")
	line(h-3, white, "R Rec   Space Pause   S Save   Q Quit")
	if a.current == nil {
		line(h-2, gray, "M Source   ↑↓ Mic   B Bits   C Channels")
		line(h-1, gray, "D Folder   F5 Refresh   T Mix / 3 files")
	} else {
		line(h-2, gray, filepath.Base(a.current.rec.f.Name()))
	}
	s.Show()
}
func (a *app) refresh(ctx malgo.Context) {
	mics, err := ctx.Devices(malgo.Capture)
	a.restoreMic(mics)
	if err != nil {
		a.message = "Mic list unavailable · F5 retry"
	}
}
func (a *app) configure(ctx malgo.Context, k *tcell.EventKey) {
	if key := k.Rune(); key >= '1' && key <= '4' && k.Key() == tcell.KeyRune {
		j := int(key-'1') / 2
		if (j == 0 && a.opt.mode == system) || (j == 1 && a.opt.mode == microphone) {
			return
		}
		step := 5
		if key == '1' || key == '3' {
			step = -5
		}
		g := a.opt.gains()
		g[j] = min(200, max(0, g[j]+step))
		if a.current != nil {
			a.current.setVolume(j, g[j])
		}
		return
	}
	if a.current != nil {
		return
	}
	switch k.Key() {
	case tcell.KeyF5:
		a.refresh(ctx)
		return
	case tcell.KeyUp, tcell.KeyDown:
		step := 1
		if k.Key() == tcell.KeyUp {
			step = -1
		}
		a.mic = (a.mic + len(a.mics) + 1 + step) % (len(a.mics) + 1)
		a.opt.mic = nil
		a.preferred = ""
		if a.mic > 0 {
			a.preferred = a.mics[a.mic-1].ID.String()
			a.opt.mic = &a.mics[a.mic-1].ID
		}
		if a.opt.mode == system {
			a.opt.mode = both
		}
	default:
		switch strings.ToLower(string(k.Rune())) {
		case "d":
			a.editor = &folderEditor{text: []rune(a.dir), cursor: len([]rune(a.dir)), selected: true}
			return
		case "t":
			if a.opt.mode != both {
				a.message = "M · Select Mic + System first"
				return
			}
			a.opt.split = !a.opt.split
		case "m":
			a.opt.mode = (a.opt.mode + 1) % 3
		case "b":
			a.opt.depth = 40 - a.opt.depth
		case "c":
			a.opt.channels = 3 - a.opt.channels
		default:
			return
		}
	}
	a.failed = false
	a.message = "R to start · " + modes[a.opt.mode]
}
func run() (result error) {
	home, e := os.UserHomeDir()
	if e != nil {
		return e
	}
	dir := flag.String("out", "", "set and remember the recording directory")
	ver := flag.Bool("version", false, "print version")
	flag.Parse()
	if *ver {
		fmt.Println("Fluxdeck Recorder", version)
		return nil
	}
	if flag.NArg() != 0 {
		return errors.New("use -out <directory> to choose a recording folder")
	}
	configDir, e := os.UserConfigDir()
	if e != nil {
		return e
	}
	configPath := filepath.Join(configDir, "Fluxdeck", "settings.json")
	a := app{dir: filepath.Join(home, "Music", "Fluxdeck"), opt: defaultSettings()}
	if runtime.GOOS != "windows" {
		a.opt.mode = microphone
	}
	if err := a.load(configPath); err != nil {
		a.notice = "Settings: " + err.Error()
	}
	last := a.snapshot()
	if *dir != "" {
		path, err := checkFolder(*dir)
		if err != nil {
			return err
		}
		a.dir = path
	}
	var backends []malgo.Backend
	if runtime.GOOS == "windows" {
		backends = []malgo.Backend{malgo.BackendWasapi, malgo.BackendDsound, malgo.BackendWinmm}
	}
	ctx, e := malgo.InitContext(backends, malgo.ContextConfig{}, nil)
	if e != nil {
		return e
	}
	defer ctx.Free()
	defer ctx.Uninit()
	s, e := tcell.NewScreen()
	if e != nil {
		return e
	}
	if e = s.Init(); e != nil {
		return e
	}
	defer s.Fini()
	s.EnablePaste()
	a.refresh(ctx.Context)
	if _, err := os.Stat(a.dir); err != nil {
		a.message = "Folder offline or new · D to change"
	}
	writer := newSaver(configPath)
	syncSettings := func() {
		if p := a.snapshot(); p != last {
			writer.submit(p)
			last = p
		}
	}
	defer func() {
		syncSettings()
		if err := writer.close(); err != nil {
			result = errors.Join(result, fmt.Errorf("settings not saved: %w", err))
		}
	}()
	events := make(chan tcell.Event, 8)
	quit := make(chan struct{})
	defer close(quit)
	go s.ChannelEvents(events, quit)
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	timer := time.NewTicker(33 * time.Millisecond)
	defer timer.Stop()
	defer a.stop(nil)
	for {
		syncSettings()
		a.draw(s)
		exit := false
		select {
		case err := <-writer.status:
			a.notice = ""
			if err != nil {
				a.notice = "Settings not saved: " + err.Error()
			}
		case <-interrupt:
			exit = true
		case ev, ok := <-events:
			if !ok {
				exit = true
				break
			}
			switch k := ev.(type) {
			case *tcell.EventPaste:
				a.pasting = k.Start()
			case *tcell.EventResize:
				s.Sync()
			case *tcell.EventKey:
				if a.editor != nil && k.Key() != tcell.KeyCtrlC {
					a.editFolder(k)
					continue
				}
				if a.pasting {
					continue
				}
				a.configure(ctx.Context, k)
				if k.Key() == tcell.KeyCtrlC || k.Key() == tcell.KeyEscape {
					exit = true
				}
				switch strings.ToLower(string(k.Rune())) {
				case "r":
					if a.current == nil {
						a.history = nil
						a.message = ""
						a.current, e = start(ctx.Context, a.dir, a.opt)
						a.failed = e != nil
						if e != nil {
							a.message = e.Error()
						}
					}
				case " ":
					if a.current != nil {
						if e := a.current.pause(); e != nil {
							a.stop(e)
						}
					}
				case "s":
					a.stop(nil)
				case "q":
					exit = true
				}
			}
		case <-timer.C:
			a.phase += 0.11
			if t := a.current; t != nil && !t.paused {
				if err := t.drain(false); err != nil {
					a.stop(err)
				} else if !t.live() {
					a.stop(errors.New("input disconnected"))
				} else {
					a.history = append(a.history, math.Min(1, math.Max(t.peak[0], t.peak[1])))
					if len(a.history) > 1024 {
						a.history = a.history[len(a.history)-1024:]
					}

				}
			}
		}
		if exit {
			a.stop(nil)
			if a.failed {
				return errors.New(a.message)
			}
			return nil
		}
	}
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "Fluxdeck:", e)
		os.Exit(1)
	}
}
