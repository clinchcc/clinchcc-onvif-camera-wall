package main

import "testing"

func TestTwoCameraGridOrientation(t *testing.T) {
	for _, c := range []struct {
		name           string
		w, h           int
		monitor, stack bool
	}{
		{"portrait viewport", 550, 820, false, true},
		{"portrait monitor with wide window", 1080, 760, true, true},
		{"landscape", 1280, 720, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := cameraGrid(2, c.w, c.h, c.monitor, 230)
			a, b := g[0], g[1]
			if c.stack {
				if a.x != b.x || a.w != c.w-20 || b.w != a.w || a.y+a.h > b.y || b.y+b.h > c.h-10 {
					t.Fatalf("invalid full-width stack: %v", g)
				}
			} else if a.y != b.y || a.x+a.w > b.x {
				t.Fatalf("invalid side-by-side: %v", g)
			}
		})
	}
}

func TestOtherCountsAndWidthFit(t *testing.T) {
	for _, n := range []int{1, 3, 4, 16} {
		g := cameraGrid(n, 561, 931, true, 249)
		if len(g) != n {
			t.Fatalf("lost cameras: %v", g)
		}
		for _, c := range g {
			if c.x < 10 || c.y < 249 || c.w <= 0 || c.h <= 0 || c.x+c.w > 551 || c.y+c.h > 921 {
				t.Fatal(c)
			}
		}
	}
	got := widthFit(area{0, 275, 550, 470}, area{-1080, 20, 1080, 650})
	if got != (area{-1080, 200, 1080, 470}) {
		t.Fatal(got)
	}
}
