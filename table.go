package openui

import "github.com/egoist/mygo/ui"

func renderTable(c *ui.Context, e *element) {
	if len(e.Children) == 0 {
		return
	}
	t := c.Theme()
	cols := make([]ui.TableColumn, len(e.Children))
	rows := 0
	for i, col := range e.Children {
		cols[i] = ui.TableColumn{ID: col.Key, Title: col.Label, MinWidth: t.Space(22)}
		if col.Type == "number" {
			cols[i].Align = ui.End
		}
		rows = max(rows, len(col.Data))
	}
	// A nil ListState lets MyGo retain the column layout and scroll offsets
	// under the table key. Only visible cells need to be materialized.
	height := t.Space(8) * float32(1+min(rows, 8))
	ui.Table(c.Key(e.Key), nil, cols, rows, func(row, col int) {
		data := e.Children[col].Data
		if row < len(data) {
			ui.Text(c, data[row]).SingleLine()
		}
	}).FillWidth().Height(height+2).Radius(t.Radius).Border(1, t.Border)
}
