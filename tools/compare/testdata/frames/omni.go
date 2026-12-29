package main

import (
	"strconv"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/state"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func makeList(st *ui.VirtualListState) *ui.Element {
	options := ui.VirtualListOptions{Count: listCount, Height: frameH, RowHeight: rowHeight, Label: heading, Overscan: 1}
	row := func(id string, i int) *ui.Element {
		return ui.Row(id, ui.Text(id+"/status", status(i)).Width(72).Height(24).FontSize(14), ui.Text(id+"/name", detail(i)).Height(24).FontSize(14)).Height(24).Gap(0)
	}

	return ui.VirtualList("list", st, options, row)
}

func makeGrid(sparse bool) (*ui.Element, func(int)) {
	values := make([]*state.Signal[string], cells)
	var lines []*ui.Element
	for y := range rows {
		var items []*ui.Element
		for x := range cols {
			i := y*cols + x
			c := background(i)
			values[i] = state.New(nil, number(i, 0))
			cell := ui.Text("cell"+strconv.Itoa(i), "").BindText(values[i]).Width(40).Height(20).FontSize(12).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
				p.Fill(a.Bounds, c, 0)
				return true
			}, false)
			items = append(items, cell)
		}
		lines = append(lines, ui.Row("line"+strconv.Itoa(y), items...).Height(20).Gap(0))
	}

	return ui.Column("grid", lines...).Gap(0), func(n int) {
		begin, end := changedCells(n, sparse)
		for i := begin; i < end; i++ {
			values[i].Set(number(i, n))
		}
	}
}

func makeDocument() *ui.Element {
	var elements []*ui.Element
	for i := range 40 {
		elements = append(elements, ui.Text("p"+strconv.Itoa(i), paragraph(i)).FontSize(14).Wrap(true))
	}

	return ui.ScrollArea("document", &ui.ScrollState{}, elements...).Height(frameH).Gap(8)
}
