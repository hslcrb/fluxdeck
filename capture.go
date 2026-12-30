package main

// #include <stdlib.h>
import "C"

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/gen2brain/malgo"
)

const (
	both = iota
	microphone
	system
)

var modes = []string{"Mic + System", "Mic only", "System only"}

type settings struct {
	format
	mode int
	mic  *malgo.DeviceID
}

type packet struct {
	source int
	at     time.Time
	data   []byte
}
type stereo [2]float64
type track struct {
	end    int64
	frames []stereo
}
type take struct {
	rec      *recording
	devices  []*malgo.Device
	queue    chan packet
	overflow chan struct{}
	paused   bool
	mode     int
	epoch    time.Time
	cursor   int64
	tracks   [2]track
	levels   [2]float64
	peak     stereo
}

func (t *take) receiver(source int) malgo.DataProc {
	return func(_ []byte, in []byte, _ uint32) {
		if len(in) == 0 {
			return
		}
		select {
		case t.queue <- packet{source, time.Now(), append([]byte(nil), in...)}:
		default:
			select {
			case t.overflow <- struct{}{}:
			default:
			}
		}
	}
}
func (t *take) open(ctx malgo.Context, source int, id *malgo.DeviceID) error {
	kind := malgo.DeviceType(malgo.Capture)
	if source == 1 {
		kind = malgo.Loopback
	}
	cfg := malgo.DefaultDeviceConfig(kind)
	cfg.SampleRate = rate
	cfg.Capture.Format = malgo.FormatF32
	cfg.Capture.Channels = 2
	cfg.PeriodSizeInMilliseconds = 20
	if id != nil {
		cfg.Capture.DeviceID = id.Pointer()
		defer C.free(cfg.Capture.DeviceID)
	}
	dev, e := malgo.InitDevice(ctx, cfg, malgo.DeviceCallbacks{Data: t.receiver(source)})
	if e != nil {
		return fmt.Errorf("%s unavailable: %w", []string{"Microphone", "WASAPI loopback"}[source], e)
	}
	t.devices = append(t.devices, dev)
	return nil
}
func start(ctx malgo.Context, dir string, opt settings) (*take, error) {
	t := &take{mode: opt.mode, queue: make(chan packet, 512), overflow: make(chan struct{}, 1)}
	ok := false
	defer func() {
		if !ok {
			t.closeDevices()
		}
	}()
	if opt.mode != system {
		if e := t.open(ctx, 0, opt.mic); e != nil {
			return nil, e
		}
	}
	if opt.mode != microphone {
		if e := t.open(ctx, 1, nil); e != nil {
			return nil, e
		}
	}
	r, e := newRecording(dir, opt.format)
	if e != nil {
		return nil, e
	}
	t.rec = r
	if e = t.resume(); e != nil {
		r.finish()
		return nil, e
	}
	ok = true
	return t, nil
}
func (t *take) closeDevices() {
	for _, d := range t.devices {
		d.Uninit()
	}
	t.devices = nil
}
func (t *take) resume() error {
	t.epoch = time.Now()
	for _, d := range t.devices {
		if e := d.Start(); e != nil {
			return e
		}
	}
	t.paused = false
	return nil
}
func (t *take) live() bool {
	for _, d := range t.devices {
		if !d.IsStarted() {
			return false
		}
	}
	return true
}
func (t *take) position(at time.Time) int64 {
	elapsed := at.Sub(t.epoch)
	return int64(elapsed/time.Second)*rate + int64(elapsed%time.Second)*rate/int64(time.Second)
}

// Timestamp both devices on one monotonic timeline. Ignore callback jitter;
// a long WASAPI gap means silence, not a reason to stall microphone capture.
func (t *take) enqueue(p packet) {
	tr := &t.tracks[p.source]
	n := int64(len(p.data) / 8)
	pos := max(int64(0), t.position(p.at)-n)
	if tr.end != 0 && abs64(pos-tr.end) < rate/25 {
		pos = tr.end
	}
	pos = max(t.cursor, pos)
	offset := int(pos - t.cursor)
	if more := offset + int(n) - len(tr.frames); more > 0 {
		tr.frames = append(tr.frames, make([]stereo, more)...)
	}
	for i := 0; i < int(n); i++ {
		for c := 0; c < 2; c++ {
			x := float64(math.Float32frombits(binary.LittleEndian.Uint32(p.data[8*i+4*c:])))
			if math.IsNaN(x) || math.IsInf(x, 0) {
				x = 0
			}
			tr.frames[offset+i][c] = x
		}
	}
	tr.end = pos + n
}
func abs64(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

func (t *take) render(n int) error {
	f := t.rec.format
	pcm := make([]byte, 0, n*f.stride())
	scale := float64(int64(1) << (f.depth - 1))
	for i := 0; i < n; i++ {
		var mix stereo
		for j := range t.tracks {
			if i >= len(t.tracks[j].frames) {
				continue
			}
			s := t.tracks[j].frames[i]
			t.levels[j] = max(t.levels[j], math.Abs(s[0]), math.Abs(s[1]))
			for c := range mix {
				mix[c] += s[c]
			}
		}
		if t.mode == both {
			mix[0] *= 0.5
			mix[1] *= 0.5
		}
		if f.channels == 1 {
			mix[0] = (mix[0] + mix[1]) * 0.5
			mix[1] = mix[0]
		}
		for c := 0; c < f.channels; c++ {
			t.peak[c] = max(t.peak[c], math.Abs(mix[c]))
			v := int32(max(-scale, min(scale-1, math.Round(mix[c]*scale))))
			pcm = append(pcm, byte(v), byte(v>>8))
			if f.depth == 24 {
				pcm = append(pcm, byte(v>>16))
			}
		}
	}
	for j := range t.tracks {
		tr := &t.tracks[j]
		tr.frames = tr.frames[min(n, len(tr.frames)):]
	}
	t.cursor += int64(n)
	return t.rec.write(pcm)
}
func (t *take) drain(final bool) error {
	t.peak = stereo{}
	t.levels = [2]float64{}
	end := t.position(time.Now())
	for i := len(t.queue); i > 0; i-- {
		t.enqueue(<-t.queue)
	}
	if final {
		for _, tr := range t.tracks {
			end = max(end, tr.end)
		}
	} else {
		end -= rate / 10
	}
	for t.cursor < end {
		if e := t.render(int(min(block, end-t.cursor))); e != nil {
			return e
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
		return t.resume()
	}
	for _, d := range t.devices {
		if e := d.Stop(); e != nil {
			return e
		}
	}
	t.paused = true
	e := t.drain(true)
	t.cursor = 0
	t.tracks = [2]track{}
	t.peak = stereo{}
	t.levels = [2]float64{}
	return e
}
func (t *take) save() error {
	var err error
	if !t.paused {
		err = t.pause()
	}
	t.closeDevices()
	return errors.Join(err, t.rec.finish())
}
