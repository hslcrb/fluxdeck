package main

import (
	"encoding/binary"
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

const version = "0.2.0"

type take struct {
	rec      *recording
	dev      *malgo.Device
	queue    chan []byte
	overflow chan struct{}
	paused   bool
	peak     int
}

func (t *take) receive(_ []byte, in []byte, _ uint32) {
	if len(in) == 0 {
		return
	}
	select {
	case t.queue <- append([]byte(nil), in...):
	default:
		select {
		case t.overflow <- struct{}{}:
		default:
		}
	}
}
func start(ctx malgo.Context, dir string) (*take, error) {
	t := &take{queue: make(chan []byte, 256), overflow: make(chan struct{}, 1)}
	cfg := malgo.DefaultDeviceConfig(malgo.Capture)
	cfg.SampleRate = rate
	cfg.Capture.Channels = 1
	cfg.Capture.Format = malgo.FormatS16
	cfg.PeriodSizeInMilliseconds = 20
	var err error
	t.dev, err = malgo.InitDevice(ctx, cfg, malgo.DeviceCallbacks{Data: t.receive})
	if err != nil {
		return nil, fmt.Errorf("check microphone & permissions: %w", err)
	}
	t.rec, err = create(dir)
	if err != nil {
		t.dev.Uninit()
		return nil, err
	}
	if err = t.dev.Start(); err != nil {
		t.dev.Uninit()
		t.rec.finish()
		return nil, err
	}
	return t, nil
}
func (t *take) drain() error {
	t.peak = 0
	for n := len(t.queue); n > 0; n-- {
		p := <-t.queue
		for i := 0; i+1 < len(p); i += 2 {
			v := int(int16(binary.LittleEndian.Uint16(p[i:])))
			t.peak = max(t.peak, v, -v)
		}
		if err := t.rec.write(p); err != nil {
			return err
		}
	}
	select {
	case <-t.overflow:
		return errors.New("audio buffer overflow")
	default:
		return nil
	}
}
func (t *take) pause() error {
	if t.paused {
		if err := t.dev.Start(); err != nil {
			return err
		}
	} else {
		if err := t.dev.Stop(); err != nil {
			return err
		}
		if err := t.drain(); err != nil {
			return err
		}
	}
	t.paused = !t.paused
	t.peak = 0
	return nil
}
func (t *take) save() error {
	t.dev.Uninit()
	err := t.drain()
	return errors.Join(err, t.rec.finish())
}

type app struct {
	dir, message, last string
	current            *take
	history            []rune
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
	status := "○ READY"
	c := int32(mint)
	var count uint64
	peak := 0
	name := "Default microphone"
	if t := a.current; t != nil {
		status = "● REC"
		c = red
		if t.paused {
			status = "Ⅱ PAUSED"
			c = 0xffc56b
		}
		count = t.rec.samples + uint64(len(t.rec.pending)/2)
		peak = t.peak
		name = filepath.Base(t.rec.f.Name())
	}
	sec := count / rate
	timer := fmt.Sprintf("%02d:%02d:%02d.%d", sec/3600, sec/60%60, sec%60, count*10/rate%10)
	if w < 43 || h < 15 {
		line(0, c, status+" "+timer)
		line(1, white, "R Rec  S Save  Q Quit")
		s.Show()
		return
	}
	line(1, mint, "▂▅█▃  FLUXDECK   /   RECORDER  "+version)
	line(3, c, status+"    "+timer)
	line(4, white, name)
	line(5, gray, "FLAC  ·  48 kHz  ·  16 bit  ·  Mono")
	db := 20 * math.Log10(float64(max(1, peak))/32768)
	bars := w - 17
	fill := max(0, int((60+db)/60*float64(bars)))
	color := int32(mint)
	if peak >= 32767 {
		color = red
	}
	line(7, color, strings.Repeat("▰", fill)+strings.Repeat("·", bars-fill)+fmt.Sprintf(" %5.1f dBFS", db))
	if len(a.history) > w-4 {
		a.history = a.history[len(a.history)-(w-4):]
	}
	line(8, mint, strings.Repeat("▁", w-4-len(a.history))+string(a.history))
	line(10, gray, a.dir)
	color = mint
	if a.failed {
		color = red
	}
	line(11, color, a.message)
	line(h-2, white, "R Record   Space Pause/Resume   S Save")
	line(h-1, gray, "Q Save & quit")
	s.Show()
}
func run() error {
	home, e := os.UserHomeDir()
	if e != nil {
		return e
	}
	dir := flag.String("out", filepath.Join(home, "Music", "Fluxdeck"), "recording directory")
	ver := flag.Bool("version", false, "print version")
	flag.Parse()
	if *ver {
		fmt.Println("Fluxdeck Recorder", version)
		return nil
	}
	if flag.NArg() != 0 {
		return errors.New("use -out <directory> to choose a recording folder")
	}
	path, e := filepath.Abs(*dir)
	if e != nil {
		return e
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
	a := app{dir: path, message: "Press R to start a new recording"}
	events := make(chan tcell.Event, 8)
	quit := make(chan struct{})
	defer close(quit)
	go s.ChannelEvents(events, quit)
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	timer := time.NewTicker(60 * time.Millisecond)
	defer timer.Stop()
	defer a.stop(nil)
	for {
		a.draw(s)
		exit := false
		select {
		case <-interrupt:
			exit = true
		case ev, ok := <-events:
			if !ok {
				exit = true
				break
			}
			switch k := ev.(type) {
			case *tcell.EventResize:
				s.Sync()
			case *tcell.EventKey:
				if k.Key() == tcell.KeyCtrlC || k.Key() == tcell.KeyEscape {
					exit = true
				}
				switch strings.ToLower(string(k.Rune())) {
				case "r":
					if a.current == nil {
						a.history = nil
						a.message = ""
						a.current, e = start(ctx.Context, path)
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
			if t := a.current; t != nil && !t.paused {
				if err := t.drain(); err != nil {
					a.stop(err)
				} else if !t.dev.IsStarted() {
					a.stop(errors.New("input disconnected"))
				} else {
					a.history = append(a.history, []rune("▁▂▃▄▅▆▇█")[min(7, int(math.Sqrt(float64(t.peak)/32768)*8))])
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
