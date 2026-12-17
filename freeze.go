package main

import "time"

const frameStall = 10 * time.Second

// Each instance belongs to one session. Frame counters intentionally do not
// compare pixels: a completely still scene still produces video frames.
type frameWatch struct {
	last, poll         time.Time
	displayed, decoded uint32
}

func (w *frameWatch) observe(now time.Time, displayed, decoded uint32, ok bool) (stalled bool) {
	// After missing stats or an unusually delayed poll (e.g. sleep), establish
	// a new baseline rather than treating the unobserved period as a stall.
	if !ok || (!w.poll.IsZero() && now.Sub(w.poll) > 3*time.Second) {
		*w = frameWatch{}
	}
	if !ok {
		return false
	}
	w.poll = now
	// Once presentation is observable, prefer it to the decoder counter.
	// Until then, use decoder progress where available.
	moved := (displayed != w.displayed) || (displayed == 0 && w.displayed == 0 && decoded != w.decoded)
	w.displayed, w.decoded = displayed, decoded
	if moved {
		w.last = now
	}
	return !w.last.IsZero() && now.Sub(w.last) >= frameStall
}
