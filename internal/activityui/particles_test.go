package activityui

import (
	"github.com/egoist/mygo/ui"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestActivityParticlesKeepPositionsAcrossResizeAndStateChange(t *testing.T) {
	v := Runtime{}
	now := time.Unix(100, 0)
	r := ui.Rect{X: 90, Y: 4, W: 80, H: 24}
	v.advanceParticles(now, r, false, false, true)
	before := append([]activityParticle(nil), v.particles...)
	v.advanceParticles(now, r, true, true, true)
	if !reflect.DeepEqual(before, v.particles) || v.workBlend != 0 || v.goldBlend != 0 {
		t.Fatal("state transition teleported or recolored particles")
	}
	v.advanceParticles(now.Add(40*time.Millisecond), r, true, true, true)
	if v.workBlend <= 0 || v.workBlend >= 1 || v.goldBlend <= 0 || v.goldBlend >= 1 {
		t.Fatal("transition skipped intermediate state")
	}
	for i, p := range v.particles {
		if math.Abs(p.x-before[i].x) > 1 || math.Abs(p.y-before[i].y) > 2 {
			t.Fatal("transition jumped", i, p, before[i])
		}
	}
	before = append([]activityParticle(nil), v.particles...)
	r.W = 360
	v.advanceParticles(now.Add(40*time.Millisecond), r, true, true, true)
	for i, p := range before {
		if p.x != v.particles[i].x || p.y != v.particles[i].y {
			t.Fatal("resize redistributed point", i)
		}
	}
	if len(v.particles) <= len(before) {
		t.Fatal("wider field did not add density")
	}
	if v.particles[len(before)].fade != 0 {
		t.Fatal("new particles pop into view")
	}
	before = append([]activityParticle(nil), v.particles...)
	r.X += 34
	r.W -= 34
	v.advanceParticles(now.Add(40*time.Millisecond), r, true, true, true)
	for i, p := range before {
		if p.x != v.particles[i].x || p.y != v.particles[i].y {
			t.Fatal("name visibility shift teleported particle", i)
		}
	}
	for i := 0; i < 80; i++ {
		r.W = float32(30 + i*25)
		v.advanceParticles(now.Add(time.Duration(i+2)*40*time.Millisecond), r, true, true, true)
	}
	if len(v.particles) > 96 {
		t.Fatal("unbounded particle pool")
	}
	before = append([]activityParticle(nil), v.particles...)
	v.advanceParticles(now.Add(4*time.Second), r, false, false, false)
	for i, p := range before {
		if p.x != v.particles[i].x || p.y != v.particles[i].y {
			t.Fatal("reduced motion moves point")
		}
	}
}
