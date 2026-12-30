package main

import (
	"github.com/gen2brain/malgo"
	"github.com/mewkiz/flac"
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
	take, e := start(ctx.Context, t.TempDir())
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
