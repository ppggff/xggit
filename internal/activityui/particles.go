package activityui

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Positions are window DIPs, never fractions multiplied by the latest width.
// Resize clips/reveals existing particles; it does not redistribute them.
type activityParticle struct {
	x, y        float64
	baseY, fade float64
}

func approach(value, target, dt float64) float64 {
	return value + (target-value)*(1-math.Exp(-dt*7))
}
func (v *Runtime) advanceParticles(now time.Time, r ui.Rect, active, gold, motion bool) {
	dt := 0.0
	first := v.last.IsZero()
	if motion && !first {
		dt = max(0, min(.15, now.Sub(v.last).Seconds()))
	}
	v.last = now
	workTarget, goldTarget := 0.0, 0.0
	if active {
		workTarget = 1
	}
	if gold {
		goldTarget = 1
	}
	if motion {
		v.workBlend = approach(v.workBlend, workTarget, dt)
		v.goldBlend = approach(v.goldBlend, goldTarget, dt)
		if first {
			v.goldBlend = goldTarget
		}
	} else {
		v.workBlend = workTarget
		v.goldBlend = goldTarget
	}
	factor := 1 + 2.5*v.workBlend
	v.phase += dt * factor
	count := min(96, max(4, int(r.W/8)))
	initial := len(v.particles) == 0
	for len(v.particles) < count {
		i := len(v.particles)
		baseY := float64((i*53+7)%97) / 97
		fade := 0.0
		if initial || !motion {
			fade = 1
		}
		v.particles = append(v.particles, activityParticle{x: float64(r.X+2) + float64((i*37+13)%101)/101*float64(max(float32(0), r.W-4)), y: float64(r.Y+2) + baseY*float64(r.H-4), baseY: baseY, fade: fade})
	}
	for i := range v.particles {
		p := &v.particles[i]
		fade := 0.0
		if i < count {
			fade = 1
		}
		if motion {
			p.fade = approach(p.fade, fade, dt)
		} else {
			p.fade = fade
		}
		if motion {
			p.x -= (.85 + float64(i%5)*.25) * factor * dt
			if dt > 0 && p.x < float64(r.X-2) {
				p.x = float64(r.X + r.W + 2)
			}
			p.baseY += float64(i%3-1) * .0015 * dt
			if p.baseY < 0 {
				p.baseY = 1
			}
			if p.baseY > 1 {
				p.baseY = 0
			}
			idleY := float64(r.Y+2) + p.baseY*float64(r.H-4)
			laneY := float64(r.Y) + float64(5+i%3*7) + p.baseY*2
			targetY := idleY + (laneY-idleY)*v.workBlend
			p.y = approach(p.y, targetY, dt)
		}
	}
	v.canvas = r
}

func (v *Runtime) paint(p *ui.Painter, r ui.Rect, active, gold, motion bool, neutral, task, update ui.Color) {
	animating := motion && (active || v.workBlend > .01 || (!v.last.IsZero() && math.Abs(v.goldBlend-boolFloat(gold)) > .01))
	v.advanceParticles(p.Now(), r, active, gold, animating)
	if animating {
		p.After(45 * time.Millisecond)
	}
	for i, dot := range v.particles {
		if dot.fade < .005 || dot.x < float64(r.X-2) || dot.x > float64(r.X+r.W+2) {
			continue
		}
		work := float32(v.workBlend)
		radius := float32(.55+float64(i%4)*.23) + .12*work
		colour := neutral.Mix(task, work)
		goldWeight := .62 * (1 - work)
		if i%6 == 0 {
			goldWeight += .86 * work
		}
		colour = colour.Mix(update, goldWeight*float32(v.goldBlend))
		alpha := float32(.25+float64(i%5)*.13) * (.72 + .46*work)
		alpha *= float32(dot.fade) * (1 + .12*float32(v.goldBlend)*(1-work))
		p.Fill(ui.Rect{X: float32(dot.x) - radius, Y: float32(dot.y) - radius, W: radius * 2, H: radius * 2}, colour.Alpha(alpha), radius)
	}
}
func boolFloat(v bool) float64 {
	if v {
		return 1
	}
	return 0
}
