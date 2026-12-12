package ui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/davidbudnick/postgres-tui/internal/types"
)

func TestSegmentColor(t *testing.T) {
	tests := []struct {
		seg  string
		want string
	}{
		{"order", "203"},
		{"orders", "75"},
		{"items", "113"},
		{"public", "207"},
		{"users", "220"},
		{"2026", "208"},
		{"01", "208"},
		{"{id}", "208"},
		{"deadbeef01", "208"},
		{"550e8400-e29b-41d4-a716-446655440000", "208"},
		{"abc123", "113"},
		{"ab", "207"},
		{"x!1", "44"},
	}
	for _, tt := range tests {
		t.Run(tt.seg, func(t *testing.T) {
			if got := segmentColor(tt.seg); got != tt.want {
				t.Fatalf("segmentColor(%q)=%s want %s", tt.seg, got, tt.want)
			}
		})
	}
}

func TestPaintName(t *testing.T) {
	base := lipgloss.NewStyle()
	dim := base.Foreground(lipgloss.Color(colorDim))
	seg := func(c, s string) string { return base.Foreground(lipgloss.Color(c)).Render(s) }
	tests := []struct {
		name  string
		in    string
		width int
		want  string
	}{
		{"zero width", "orders", 0, ""},
		{"single", "orders", 20, seg("75", "orders")},
		{"underscore", "order_items", 20, seg("203", "order") + dim.Render("_") + seg("113", "items")},
		{"schema dot", "public.orders", 20, seg("207", "public") + dim.Render(".") + seg("75", "orders")},
		{"empty segment", "_2026", 20, dim.Render("_") + seg("208", "2026")},
		{"truncated keeps full color", "order_items", 8, seg("203", "order") + dim.Render("_") + seg("113", "i") + dim.Render("…")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := paintName(base, tt.in, tt.width)
			if got != tt.want {
				t.Fatalf("paintName=%q want %q", got, tt.want)
			}
			if tt.width > 0 && lipgloss.Width(got) > tt.width {
				t.Fatalf("width %d > %d", lipgloss.Width(got), tt.width)
			}
		})
	}
}

func TestPaintNameCellAndUnderline(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"cell pads", stripANSI(paintNameCell(lipgloss.NewStyle(), "orders", 9)), "orders   "},
		{"cell truncates", stripANSI(paintNameCell(lipgloss.NewStyle(), "order_items", 6)), "order…"},
		{"underline missing", underlineName(selectedStyle, " x ", "y"), selectedStyle.Render(" x ")},
		{"underline empty", underlineName(selectedStyle, " x ", ""), selectedStyle.Render(" x ")},
		{"underline found", underlineName(selectedStyle, "▣ orders 5", "orders"),
			selectedStyle.Render("▣ ") + selectedStyle.Underline(true).Render("orders") + selectedStyle.Render(" 5")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("got %q want %q", tt.got, tt.want)
			}
		})
	}
}

func TestNameColorsInViews(t *testing.T) {
	items := lipgloss.NewStyle().Foreground(lipgloss.Color("113")).Render("items")
	obj := &types.SchemaObject{Schema: "public", Name: "order_items", Kind: types.ObjectTable}
	tests := []struct {
		name   string
		render func(m Model) string
		want   string
	}{
		{"sidebar", func(m Model) string { m.Focus = focusContent; m.SidebarCursor = 0; return m.viewSidebar(40, 40) }, items},
		{"sidebar selected", func(m Model) string {
			for i, r := range m.buildSidebarRows() {
				if r.label == "order_items" {
					m.SidebarCursor = i
				}
			}
			return m.viewSidebar(40, 40)
		}, selectedStyle.Underline(true).Render("order_items")},
		{"schema list selected", func(m Model) string {
			m.Focus = focusContent
			m.SelectedObjIdx = 1
			return m.viewSchemaOverviewContent(80, 30)
		}, selectedStyle.Underline(true).Render("order_items")},
		{"schema list zebra", func(m Model) string { return m.viewSchemaOverviewContent(80, 30) }, zebraStyle.Foreground(lipgloss.Color("113")).Render("items")},
		{"preview", func(m Model) string { m.SelectedObjIdx = 1; return m.viewBrowserPreviewContent(80, 30) }, titleStyle.Foreground(lipgloss.Color("113")).Render("items")},
		{"data header", func(m Model) string { m.CurrentObject = obj; return m.viewTableDataContent(80, 30) }, headerStyle.Foreground(lipgloss.Color("113")).Render("items")},
		{"structure header", func(m Model) string { m.CurrentObject = obj; return m.viewTableDetailContent(80, 30) }, headerStyle.Foreground(lipgloss.Color("113")).Render("items")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := workspaceWithObjects(types.ScreenBrowser)
			m.Schemas = []types.SchemaInfo{{Name: "public", TableCount: 5}}
			if got := tt.render(m); !strings.Contains(got, tt.want) {
				t.Fatalf("missing %q in %q", tt.want, got)
			}
		})
	}
}
