package main

import "math"

type area struct{ x, y, w, h int }

func cameraGrid(count, w, h int, portraitMonitor bool, startY int) []area {
	if count == 0 || w < 22 || h <= startY+10 {
		return nil
	}
	cols := int(math.Ceil(math.Sqrt(float64(count))))
	if count == 2 && (h > w || portraitMonitor) {
		cols = 1
	}
	rows := (count + cols - 1) / cols
	const gap = 6
	usableW := w - 20 - (cols-1)*gap
	usableH := h - startY - 10 - (rows-1)*gap
	if usableW < cols || usableH < rows {
		return nil
	}
	cells := make([]area, count)
	for i := range cells {
		col, row := i%cols, i/cols
		x0, x1 := col*usableW/cols, (col+1)*usableW/cols
		y0, y1 := row*usableH/rows, (row+1)*usableH/rows
		cells[i] = area{10 + x0 + col*gap, startY + y0 + row*gap, x1 - x0, y1 - y0}
	}
	return cells
}

func widthFit(window, work area) area {
	height := min(window.h, work.h)
	return area{work.x, max(work.y, min(window.y, work.y+work.h-height)), work.w, height}
}
