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

func TestOtherCameraCounts(t *testing.T) {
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
}

func TestOwnRowAndOrder(t *testing.T) {
	cells := cameraGrid(5, 1000, 800, false, 140, false, true, false, false, false)
	if len(cells) != 5 || cells[1].x != 10 || cells[1].w != 980 {
		t.Fatalf("second camera needs an exclusive full-width row: %+v", cells)
	}
	if cells[0].y+cells[0].h >= cells[1].y || cells[1].y+cells[1].h >= cells[2].y || cells[2].y != cells[4].y {
		t.Fatalf("row partitions or order incorrect: %+v", cells)
	}
	a := []int{1, 2, 3, 4}
	if !moveInOrder(a, 0, 2) || a[0]!=2 || a[1]!=3 || a[2]!=1 || a[3]!=4 ||
		!moveInOrder(a, 2, 0) || a[0]!=1 || a[1]!=2 || a[2]!=3 || a[3]!=4 ||
		moveInOrder(a, 0, 0) || moveInOrder(a, -1, 8) {
		t.Fatalf("unexpected reorder: %v", a)
	}
}
