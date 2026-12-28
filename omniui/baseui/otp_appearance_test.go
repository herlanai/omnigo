package baseui

import "testing"

func TestOTPCellAppearance(t *testing.T) {
	s := surface(t)
	b := NewTextBuffer("12")
	var cells []SurfaceAppearance
	e := InputOTP("code", "Code", b, 4).Placeholder("·").WithSurfacePainter(func(p *Painter, a SurfaceAppearance) bool {
		cells = append(cells, a)
		if a.First {
			p.Fill(a.Bounds, p.Theme().Accent, 8)
		}
		return a.First
	}, false)
	mount(t, s, e)
	s.Focus("code")
	b.Select(1, 2)
	if _, err := s.Render(); err != nil {
		t.Fatal(err)
	}
	if len(cells) != 4 {
		t.Fatal(len(cells))
	}
	for i, cell := range cells {
		if cell.First != (i == 0) || cell.Focused != (i == 2) || cell.Selected != (i == 1) || cell.Bounds.W <= 0 || cell.Disabled {
			t.Fatal(i, cell)
		}
	}
	cells = nil
	mount(t, s, e.Disabled(true))
	if _, err := s.Render(); err != nil {
		t.Fatal(err)
	}
	if len(cells) != 4 || cells[2].Focused || !cells[2].Disabled {
		t.Fatal(cells)
	}
}
