package baseui

import (
	"fmt"
	"testing"
)

func BenchmarkDataTable10K(b *testing.B) {
	cols := []TableColumn{{ID: "name", Title: "Name", Width: 160, Sortable: true}, {ID: "team", Title: "Team", Width: 100}}
	rows := make([]DataRow, 10000)
	for i := range rows {
		rows[i] = DataRow{Key: fmt.Sprint(i), Cells: map[string]string{"name": fmt.Sprintf("Member %04d", i*1987%10000), "team": "Design"}}
	}
	for _, column := range []string{"", "name"} {
		b.Run("sort="+column, func(b *testing.B) {
			s := NewDataTableState(20)
			s.SortColumn = column
			b.ReportAllocs()
			for b.Loop() {
				DataTable("table", s, cols, rows)
			}
		})
	}
}
