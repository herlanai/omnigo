// The CPU-frame test and both native windows share their data and updates.
package main

import (
	"image/color"
	"strconv"
	"strings"
)

const (
	frameW    = 800
	frameH    = 600
	listCount = 100000
	rowHeight = 56
	cols      = 20
	rows      = 30
	cells     = cols * rows
)

func heading(i int) string   { return "Event " + strconv.Itoa(100000+i) }
func status(i int) string    { return [...]string{"Read", "Write", "Move", "Add"}[i%4] }
func detail(i int) string    { return "workspace/files/document-" + strconv.Itoa(100000+i) + ".go" }
func number(i, n int) string { return strconv.Itoa((i + n) % 1000) }
func background(i int) color.NRGBA {
	return color.NRGBA{R: uint8(180 + i%68), G: uint8(190 + i*7%60), B: uint8(204 + i*13%48), A: 255}
}
func paragraph(i int) string {
	return "Section " + strconv.Itoa(i+1) + ". " + strings.Repeat("A writer can scroll the document, change the width of the window and review the next sentence. ", 5)
}
func width(n int) int { return frameW - n%161 }

func scrollPosition(n int, jump bool) int {
	if jump {
		return ((n % 90000) * 7919 % 90000) * rowHeight
	}
	return (n % 600000) * 8
}

// On a sparse frame exactly one cell changes, including after a full cycle.
func changedCells(n int, sparse bool) (int, int) {
	if !sparse {
		return 0, cells
	}
	index := (n * 503) % cells
	return index, index + 1
}
