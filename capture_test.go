package main

import (
	"bytes"
	"encoding/binary"
	"github.com/gen2brain/malgo"
	"github.com/mewkiz/flac"
	"math"
	"testing"
	"time"
)

func TestVirtualMic(t *testing.T) {
	// malgo v0.11.24 omits ma_backend_custom before ma_backend_null.
	ctx, e := malgo.InitContext([]malgo.Backend{malgo.BackendNull + 1}, malgo.ContextConfig{}, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer ctx.Free()
	defer ctx.Uninit()
	take, e := start(ctx.Context, t.TempDir(), settings{mode: microphone, format: format{1, 16}})
	if e != nil {
		t.Fatal(e)
	}
	time.Sleep(250 * time.Millisecond)
	if e = take.pause(); e != nil {
		t.Fatal(e)
	}
	n := take.rec.samples + uint64(len(take.rec.pending)/2)
	if n == 0 {
		t.Fatal("no samples")
	}
	time.Sleep(100 * time.Millisecond)
	if len(take.queue) != 0 {
		t.Fatal("capturing during pause")
	}
	if e = take.pause(); e != nil {
		t.Fatal(e)
	}
	time.Sleep(250 * time.Millisecond)
	if e = take.save(); e != nil {
		t.Fatal(e)
	}
	s, e := flac.Open(take.rec.f.Name())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if s.Info.NSamples <= n {
		t.Fatal("resume failed")
	}
}

func TestMixedTimeline(t *testing.T) {
	epoch := time.Now()
	m := take{gain: [2]float64{0.5, 0.5}, mode: both, epoch: epoch, rec: &recording{format: format{2, 24}}}
	send := func(source int, ms int, l, r float32) {
		var data []byte
		for range 480 {
			for _, v := range []float32{l, r} {
				data = binary.LittleEndian.AppendUint32(data, math.Float32bits(v))
			}
		}
		m.enqueue(packet{source, epoch.Add(time.Duration(ms) * time.Millisecond), data})
	}
	send(0, 10, 0.5, 0.5)
	send(1, 10, 0.25, -0.25)
	if e := m.render(480); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(m.rec.pending[:6], []byte{0, 0, 48, 0, 0, 16}) {
		t.Fatal(m.rec.pending[:6])
	}
	m.rec.pending = nil
	for i := 0; i < 6; i++ {
		send(0, 20+10*i, 0.5, 0.5)
	}
	send(1, 70, -0.5, -0.5)
	if e := m.render(2880); e != nil {
		t.Fatal(e)
	}
	if m.rec.pending[2] != 32 || m.rec.pending[5*480*6+2] != 0 {
		t.Fatal("loopback gap misaligned")
	}
}
