package main

import (
	"encoding/binary"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/gen2brain/malgo"
)

func testTake(t *testing.T) *take {
	t.Helper()
	r, e := newRecording(t.TempDir(), format{2, 24})
	if e != nil {
		t.Fatal(e)
	}
	return &take{rec: r, active: [2]bool{true, true}, gain: [2]float64{0.5, 0.5}, target: [2]float64{0.5, 0.5}, queue: make(chan packet, 32), epoch: time.Now().Add(-time.Second)}
}
func testPacket(source int, at time.Time, level float32) packet {
	data := make([]byte, 480*8)
	for i := 0; i < len(data); i += 4 {
		binary.LittleEndian.PutUint32(data[i:], math.Float32bits(level))
	}
	return packet{source, at, data}
}
func TestNoPacketsNoFakeRecording(t *testing.T) {
	m := testTake(t)
	if err := m.drain(false); err != nil {
		t.Fatal(err)
	}
	if m.cursor != 0 || m.rec.samples != 0 {
		t.Fatal("invented samples")
	}
	if err := m.save(); err == nil || !strings.Contains(err.Error(), "No audio") {
		t.Fatal(err)
	}
	if _, e := os.Stat(m.rec.f.Name()); !os.IsNotExist(e) {
		t.Fatal("phantom file", e)
	}
}
func TestSilentVsMuted(t *testing.T) {
	for _, v := range []float32{0, .5} {
		m := testTake(t)
		m.gain = [2]float64{}
		m.target = m.gain
		m.queue <- testPacket(0, time.Now(), v)
		a := app{current: m}
		a.stop(nil)
		if a.failed || !strings.Contains(a.report, "Silent mix") || m.audible || m.signal[0] != (v != 0) {
			t.Fatal(a.message, a.report, m.signal)
		}
		if len(readTrack(t, m.rec)) == 0 {
			t.Fatal("legitimate silent PCM should be kept")
		}
	}
}
func TestLatePackets(t *testing.T) {
	m := testTake(t)
	at := time.Now()
	// Several buffers delivered together must not replace the preceding audio.
	for i := 1; i <= 12; i++ {
		m.queue <- testPacket(1, at, float32(i)/16)
	}
	if e := m.save(); e != nil {
		t.Fatal(e)
	}
	samples := readTrack(t, m.rec)
	if len(samples) < 12*480*2 {
		t.Fatal("short take", len(samples))
	}
	for i := 0; i < 12; i++ {
		if samples[i*960] != int32(i+1)<<18 {
			t.Fatal("lost audio", i, samples[i*960])
		}
	}
	if !m.audible || m.signal != [2]bool{false, true} {
		t.Fatal("signal report")
	}
}
func TestOutputSelection(t *testing.T) {
	a := app{opt: defaultSettings(), dir: t.TempDir()}
	var first, second malgo.DeviceInfo
	first.ID[0] = 11
	second.ID[0] = 22
	a.restoreOutput([]malgo.DeviceInfo{first, second})
	a.configure(malgo.Context{}, tcell.NewEventKey(tcell.KeyRight, 0, 0))
	p := a.snapshot()
	if p.Output != first.ID.String() {
		t.Fatal("no selection")
	}
	path := a.dir + "/test.json"
	if err := p.save(path); err != nil {
		t.Fatal(err)
	}
	b := app{opt: defaultSettings()}
	if err := b.load(path); err != nil {
		t.Fatal(err)
	}
	b.restoreOutput([]malgo.DeviceInfo{second, first})
	if b.output != 2 || *b.opt.output != first.ID {
		t.Fatal("selection not restored")
	}
	b.restoreOutput([]malgo.DeviceInfo{second})
	if b.opt.output != nil || b.snapshot() != p {
		t.Fatal("missing output not handled")
	}
	b.opt.mix = [2]int{}
	b.current = &take{}
	b.configure(malgo.Context{}, tcell.NewEventKey(tcell.KeyRune, '0', 0))
	if b.opt.mix != [2]int{50, 50} || b.current.target != [2]float64{.5, .5} {
		t.Fatal("gain reset")
	}
}
