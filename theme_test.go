package openui_test

import (
	"testing"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
)

// TestTheme pins the shadcn/ui neutral tokens the components are drawn
// in: a change here changes every host that applies the theme.
func TestTheme(t *testing.T) {
	for _, tc := range []struct {
		dark                                                 bool
		background, text, primary, onPrimary, border, danger string
	}{
		{false, "#ffffff", "#09090b", "#18181b", "#fafafa", "#e4e4e7", "#dc2626"},
		{true, "#09090b", "#fafafa", "#fafafa", "#18181b", "#27272a", "#f87171"},
	} {
		th := openui.Theme(tc.dark)
		for name, got := range map[string][2]ui.Color{
			"Background": {th.Background, ui.Hex(tc.background)},
			"Text":       {th.Text, ui.Hex(tc.text)},
			"Accent":     {th.Accent, ui.Hex(tc.primary)},
			"AccentText": {th.AccentText, ui.Hex(tc.onPrimary)},
			"Border":     {th.Border, ui.Hex(tc.border)},
			"Danger":     {th.Danger, ui.Hex(tc.danger)},
			// Status colours stay grey; only errors are red.
			"Success": {th.Success, ui.Hex(tc.text)},
			"Warning": {th.Warning, ui.Hex(tc.text)},
		} {
			if got[0] != got[1] {
				t.Errorf("Theme(%v).%s = %v, want %v", tc.dark, name, got[0], got[1])
			}
		}
		if th.Dark != tc.dark || th.Radius != 8 || th.FontSize != 14 {
			t.Errorf("Theme(%v): Dark %v, Radius %v, FontSize %v", tc.dark, th.Dark, th.Radius, th.FontSize)
		}
	}
	// Hosts start from the theme and change it: each call is their own.
	a := openui.Theme(false)
	a.Accent = ui.Hex("#7c3aed")
	if openui.Theme(false).Accent != ui.Hex("#18181b") {
		t.Fatal("changing one theme changed the next")
	}
}
