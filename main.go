package main

import (
	"bufio"
	"flag"
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/gopxl/beep/v2/speaker"
	"github.com/mattn/go-runewidth"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const version = "0.1.0"

type app struct {
	paths                 []string
	cursor, index, volume int
	track                 *deck
	repeat                bool
	message               string
	history               []rune
}

func (a *app) stop() {
	speaker.Clear()
	if a.track != nil {
		a.track.file.Close()
		a.track = nil
	}
}
func (a *app) play(i int) {
	a.stop()
	a.index = (i + len(a.paths)) % len(a.paths)
	a.cursor = a.index
	a.history = nil
	d, err := openTrack(a.paths[a.index])
	if err != nil {
		a.message = err.Error()
		return
	}
	a.message = ""
	a.track = d
	d.volume = a.volume
	speaker.Play(d)
}
func stamp(n int) string { return fmt.Sprintf("%02d:%02d", n/60, n%60) }
func (a *app) draw(s tcell.Screen) {
	w, h := s.Size()
	base := tcell.StyleDefault.Background(tcell.NewHexColor(0x101216))
	s.SetStyle(base)
	s.Clear()
	const (
		mint  = 0x8affe0
		white = 0xf3f5fa
		gray  = 0x97a2b1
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
	if w < 44 || h < 15 {
		line(0, white, "Resize terminal to 44 x 15")
		s.Show()
		return
	}
	line(1, mint, "▂▅█▃  FLUXDECK   /   v"+version)
	mode := "QUEUE"
	if a.repeat {
		mode = "REPEAT ONE"
	}
	line(2, gray, fmt.Sprintf("%s  ·  %d tracks  ·  VOL %d%%", mode, len(a.paths), a.volume))
	status := "■ STOPPED"
	if d := a.track; d != nil {
		speaker.Lock()
		paused, p, total, peak := d.paused, d.file.Position(), d.file.Len(), d.peak
		d.peak = 0
		speaker.Unlock()
		status = "▶ PLAY"
		if paused {
			status = "Ⅱ PAUSE"
		}
		rate := int(d.format.SampleRate)
		line(5, gray, fmt.Sprintf("IN %d Hz   →   OUT 48 kHz / 16 bit", rate))
		if !paused {
			a.history = append(a.history, []rune("▁▂▃▄▅▆▇█")[min(7, int(math.Sqrt(peak)*10))])
		}
		if len(a.history) > w-4 {
			a.history = a.history[len(a.history)-(w-4):]
		}
		line(6, mint, strings.Repeat("▁", w-4-len(a.history))+string(a.history))
		size := w - 18
		filled := min(size, max(0, p*size/max(1, total)))
		line(7, white, stamp(p/rate)+" "+strings.Repeat("━", filled)+strings.Repeat("┄", size-filled)+" "+stamp(total/rate))
	}
	line(4, white, status+"  "+filepath.Base(a.paths[a.index]))
	line(8, 0xffaa77, a.message)
	rows := h - 12
	start := min(max(0, a.cursor-rows/2), max(0, len(a.paths)-rows))
	for i := start; i < min(start+rows, len(a.paths)); i++ {
		c := int32(gray)
		mark := " "
		if i == a.index {
			mark = "•"
			c = white
		}
		if i == a.cursor {
			mark = "›"
			c = mint
		}
		line(9+i-start, c, fmt.Sprintf("%s %02d  %s", mark, i+1, filepath.Base(a.paths[i])))
	}
	line(h-3, gray, filepath.Dir(a.paths[a.cursor]))
	line(h-2, white, "↑↓ Select   Enter Play   Space Pause")
	line(h-1, gray, "←→ 5s   +/- Vol   N/P Skip   R Loop   Q Exit")
	s.Show()
}
func (a *app) key(k *tcell.EventKey) bool {
	switch k.Key() {
	case tcell.KeyCtrlC, tcell.KeyEscape:
		return false
	case tcell.KeyUp:
		a.cursor = max(0, a.cursor-1)
	case tcell.KeyDown:
		a.cursor = min(len(a.paths)-1, a.cursor+1)
	case tcell.KeyHome:
		a.cursor = 0
	case tcell.KeyEnd:
		a.cursor = len(a.paths) - 1
	case tcell.KeyEnter:
		a.play(a.cursor)
	case tcell.KeyLeft, tcell.KeyRight:
		if a.track != nil {
			step := 5
			if k.Key() == tcell.KeyLeft {
				step = -5
			}
			speaker.Lock()
			err := a.track.seek(step)
			speaker.Unlock()
			if err != nil {
				a.message = err.Error()
			}
		}
	case tcell.KeyRune:
		switch strings.ToLower(string(k.Rune())) {
		case "q":
			return false
		case "n":
			a.play(a.index + 1)
		case "p":
			a.play(a.index - 1)
		case "r":
			a.repeat = !a.repeat
		case " ":
			if a.track == nil {
				a.play(a.cursor)
			} else {
				speaker.Lock()
				a.track.paused = !a.track.paused
				speaker.Unlock()
			}
		case "+", "=", "-":
			step := 5
			if k.Rune() == '-' {
				step = -5
			}
			a.volume = min(100, max(0, a.volume+step))
			if a.track != nil {
				speaker.Lock()
				a.track.volume = a.volume
				speaker.Unlock()
			}
		}
	}
	return true
}
func (a *app) tick() {
	if d := a.track; d != nil {
		speaker.Lock()
		done, err := d.done, d.Err()
		speaker.Unlock()
		if done {
			if err != nil {
				a.stop()
				a.message = err.Error()
			} else if a.repeat {
				a.play(a.index)
			} else if a.index+1 < len(a.paths) {
				a.play(a.index + 1)
			} else {
				a.stop()
				a.message = "Queue complete"
			}
		}
	}
}
func run() error {
	all := flag.Bool("all", false, "include WAV and MP3 alongside FLAC")
	ver := flag.Bool("version", false, "print version")
	flag.Parse()
	if *ver {
		fmt.Println("Fluxdeck", version)
		return nil
	}
	root := flag.Arg(0)
	if root == "" {
		root = "."
	}
	paths, err := library(root, *all)
	if len(paths) == 0 && flag.NArg() == 0 {
		fmt.Print("Fluxdeck / No tracks here. Paste a music folder: ")
		input, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		paths, err = library(strings.Trim(strings.TrimSpace(input), "\""), *all)
	}
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return fmt.Errorf("no tracks found (use -all for MP3 and WAV)")
	}
	s, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err = s.Init(); err != nil {
		return err
	}
	defer s.Fini()
	if err = speaker.Init(output, 4800); err != nil {
		return err
	}
	defer speaker.Close()
	a := app{paths: paths, volume: 80}
	defer a.stop()
	a.play(0)
	events := make(chan tcell.Event, 8)
	quit := make(chan struct{})
	defer close(quit)
	go s.ChannelEvents(events, quit)
	timer := time.NewTicker(80 * time.Millisecond)
	defer timer.Stop()
	for {
		a.draw(s)
		select {
		case e, ok := <-events:
			if !ok {
				return nil
			}
			switch k := e.(type) {
			case *tcell.EventKey:
				if !a.key(k) {
					return nil
				}
			case *tcell.EventResize:
				s.Sync()
			}
		case <-timer.C:
			a.tick()
		}
	}
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "Fluxdeck:", e)
		os.Exit(1)
	}
}
