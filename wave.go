package main

import (
	"github.com/gdamore/tcell/v2"
	"math"
)

func spectrum(angle, gain float64) tcell.Color {
	rgb := func(offset float64) int32 { return int32((154 + 101*math.Cos(angle+offset)) * gain) }
	return tcell.NewRGBColor(rgb(0), rgb(-2*math.Pi/3), rgb(2*math.Pi/3))
}

// The live envelope follows recent stereo peaks. Only the idle animation
// generates synthetic amplitudes. Color continues moving during pause.
func (a *app) wave(s tcell.Screen, base tcell.Style, width, y, height int) {
	mid := float64(height-1) / 2
	for x := 0; x < width; x++ {
		u := float64(x) / float64(width)
		phase := u*2*math.Pi - a.phase
		amp := 0.0
		if a.current == nil {
			amp = 0.12 + 0.72*math.Abs(math.Sin(phase*1.6)*math.Cos(phase*0.8+a.phase*0.3))
		} else {
			for k := -1; k <= 1; k++ {
				idx := len(a.history) - width + x + k
				if idx >= 0 && idx < len(a.history) {
					v := math.Log1p(99*a.history[idx]) / math.Log(100)
					if k != 0 {
						v *= 0.72
					}
					amp = max(amp, v)
				}
			}
		}
		for j := 0; j < height; j++ {
			dist := math.Abs(float64(j) - mid)
			v := amp*mid - dist + 0.95
			if v <= 0 {
				continue
			}
			r := '█'
			if v < 1 {
				if j > height/2 {
					r = '▀'
				} else {
					r = '▄'
				}
			}
			if amp == 0 {
				r = '─'
				if j != height/2 {
					continue
				}
			}
			col := spectrum(phase+dist*0.11, 0.62+0.38*dist/max(1, mid))
			s.SetContent(x+2, y+j, r, nil, base.Foreground(col))
		}
	}
}
