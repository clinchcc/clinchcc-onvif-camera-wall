package main

import (
	"testing"
	"time"
)

func TestFrameWatch(t *testing.T) {
	base := time.Unix(100, 0)
	var w frameWatch
	for i := 0; i < 40; i++ {
		if w.observe(base.Add(time.Duration(i)*time.Second), uint32(i+1), uint32(i+1), true) {
			t.Fatal("still scene with arriving frames treated as frozen")
		}
	}
	for i := 40; i <= 47; i++ {
		if got := w.observe(base.Add(time.Duration(i)*time.Second), 40, uint32(i+4), true); got != (i == 47) {
			t.Fatalf("stall at t=%d: %v", i, got)
		}
	}
	if w.observe(base.Add(50*time.Second), 41, 80, true) {
		t.Fatal("continued stall after a new frame")
	}
	if w.observe(base.Add(100*time.Second), 41, 80, true) {
		t.Fatal("stalled across sleep")
	}
	if w.observe(base.Add(101*time.Second), 41, 80, false) {
		t.Fatal("stalled without valid stats")
	}
}

func TestFrameWatchDecoderFallback(t *testing.T) {
	base := time.Unix(100, 0)
	var w frameWatch
	for i := 0; i < 15; i++ {
		if w.observe(base.Add(time.Duration(i)*time.Second), 0, 0, true) {
			t.Fatal("no established counters")
		}
	}
	for i := 15; i <= 23; i++ {
		if got := w.observe(base.Add(time.Duration(i)*time.Second), 0, 1, true); got != (i == 23) {
			t.Fatalf("decoder stall at t=%d: %v", i, got)
		}
	}
}
