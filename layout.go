package main

import "math"

type area struct{ x, y, w, h int }

func cameraGrid(count, w, h int, portraitMonitor bool, startY int, ownRow ...bool) []area {
	if count == 0 || w < 22 || h <= startY+10 {
		return nil
	}
	cols := int(math.Ceil(math.Sqrt(float64(count))))
	if count == 2 && (h > w || portraitMonitor) {
		cols = 1
	}
	type slot struct{ row, col, cols int }
	slots := make([]slot, count)
	row, col := 0, 0
	for i := range slots {
		if i < len(ownRow) && ownRow[i] {
			if col != 0 {
				row, col = row+1, 0
			}
			slots[i] = slot{row, 0, 1}
			row++
		} else {
			slots[i] = slot{row, col, cols}
			col++
			if col == cols {
				row, col = row+1, 0
			}
		}
	}
	rows := row
	if col > 0 {
		rows++
	}
	const gap = 6
	usableH := h - startY - 10 - (rows-1)*gap
	if usableH < rows {
		return nil
	}
	cells := make([]area, count)
	for i, s := range slots {
		usableW := w - 20 - (s.cols-1)*gap
		if usableW < s.cols {
			return nil
		}
		x0, x1 := s.col*usableW/s.cols, (s.col+1)*usableW/s.cols
		y0, y1 := s.row*usableH/rows, (s.row+1)*usableH/rows
		cells[i] = area{10 + x0 + s.col*gap, startY + y0 + s.row*gap, x1 - x0, y1 - y0}
	}
	return cells
}

func moveInOrder[T any](items []T, from, to int) bool {
	if from == to || from < 0 || to < 0 || from >= len(items) || to >= len(items) {
		return false
	}
	picked := items[from]
	if from < to {
		copy(items[from:to], items[from+1:to+1])
	} else {
		copy(items[to+1:from+1], items[to:from])
	}
	items[to] = picked
	return true
}
