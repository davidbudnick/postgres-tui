package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/davidbudnick/postgres-tui/internal/cmd"
	"github.com/davidbudnick/postgres-tui/internal/db"
	"github.com/davidbudnick/postgres-tui/internal/testutil"
	"github.com/davidbudnick/postgres-tui/internal/types"
)

// lastPageModel returns a table-data model backed by a controllable mock.
func lastPageModel(t *testing.T, rows int) (Model, *testutil.MockPG) {
	t.Helper()
	cfg, err := db.NewConfig(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	mock := testutil.NewMockPG()
	m := NewModel()
	m.Width, m.Height = 120, 40
	m.Cmds = cmd.NewCommands(cfg, mock)
	m.PageSize = 10
	o := types.SchemaObject{Schema: "public", Name: "users", Kind: types.ObjectTable}
	m.CurrentObject = &o
	m.Screen = types.ScreenTableData
	m.Focus = focusContent
	m.TableData = pageRows(rows)
	return m, mock
}

// pageRows builds a one-column result with n rows.
func pageRows(n int) types.QueryResult {
	r := types.QueryResult{Columns: []string{"id"}, IsSelect: true}
	for i := range n {
		r.Rows = append(r.Rows, []string{fmt.Sprint(i)})
	}
	return r
}

// runCmd executes a command and feeds its message back into the model.
func runCmd(t *testing.T, m Model, c tea.Cmd) (Model, tea.Cmd) {
	t.Helper()
	if c == nil {
		t.Fatal("expected command")
	}
	nm, next := m.Update(c())
	return nm.(Model), next
}

func TestKeysTableDataGLandsOnLastPage(t *testing.T) {
	tests := []struct {
		name       string
		count      int
		lastRows   int
		wantOffset int
	}{
		{"partial last page", 25, 5, 20},
		{"exact multiple", 30, 10, 20},
		{"empty table", 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, mock := lastPageModel(t, 10)
			mock.RowCount = tt.count
			mock.Data = pageRows(tt.lastRows)
			nm, c := m.keysTableData("G")
			m = nm.(Model)
			if !m.Loading {
				t.Fatal("expected loading")
			}
			m, c = runCmd(t, m, c)
			m, c = runCmd(t, m, c)
			if c != nil {
				t.Fatal("unexpected command")
			}
			if m.DataOffset != tt.wantOffset || m.DataCursor != max(tt.lastRows-1, 0) {
				t.Fatalf("offset=%d cursor=%d", m.DataOffset, m.DataCursor)
			}
			if m.tableDataHasMore() || m.dataLandLast {
				t.Fatal("expected last page")
			}
			if tt.wantOffset > 0 && !strings.Contains(m.render(), "last page") {
				t.Fatal("meta missing last page")
			}
		})
	}
}

func TestKeysTableDataGStaysOnLoadedPage(t *testing.T) {
	tests := []struct {
		name string
		rows int
		want int
	}{
		{"partial page", 4, 3},
		{"empty page", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := lastPageModel(t, tt.rows)
			nm, c := m.keysTableData("G")
			if c != nil || nm.(Model).DataCursor != tt.want {
				t.Fatalf("cursor=%d", nm.(Model).DataCursor)
			}
		})
	}
}

func TestApplyRowCountBranches(t *testing.T) {
	tests := []struct {
		name    string
		msg     sequencedCountMsg
		noObj   bool
		wantErr bool
		wantCmd bool
	}{
		{"stale", sequencedCountMsg{TableRowCountMsg: types.TableRowCountMsg{Count: 5}, seq: -1}, false, false, false},
		{"error", sequencedCountMsg{TableRowCountMsg: types.TableRowCountMsg{Err: fmt.Errorf("boom")}}, false, true, false},
		{"no object", sequencedCountMsg{TableRowCountMsg: types.TableRowCountMsg{Count: 5}}, true, false, false},
		{"loads", sequencedCountMsg{TableRowCountMsg: types.TableRowCountMsg{Count: 5}}, false, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := lastPageModel(t, 10)
			m.contentSeq = 3
			if tt.msg.seq == 0 {
				tt.msg.seq = 3
			}
			if tt.noObj {
				m.CurrentObject = nil
			}
			nm, c := m.Update(tt.msg)
			if (nm.(Model).Err != nil) != tt.wantErr || (c != nil) != tt.wantCmd {
				t.Fatalf("err=%v cmd=%v", nm.(Model).Err, c != nil)
			}
		})
	}
}

func TestApplyTableDataKeepsLandLastOnEmptyPage(t *testing.T) {
	m, mock := lastPageModel(t, 10)
	m.dataLandLast = true
	mock.Data = pageRows(3)
	nm, c := m.applyTableData(types.TableDataLoadedMsg{Result: pageRows(0), Offset: 20})
	m = nm.(Model)
	if !m.dataLandLast {
		t.Fatal("land-last dropped")
	}
	m, _ = runCmd(t, m, c)
	if m.DataOffset != 10 || m.DataCursor != 2 || !m.dataLastPage {
		t.Fatalf("offset=%d cursor=%d", m.DataOffset, m.DataCursor)
	}
}

func TestLeavingTableCancelsLastPageJump(t *testing.T) {
	tests := []struct {
		name      string
		leave     string
		afterRows bool
		want      types.Screen
	}{
		{"esc during count", "esc", false, types.ScreenBrowser},
		{"query during count", ":", false, types.ScreenQuery},
		{"esc during page load", "esc", true, types.ScreenBrowser},
		{"query during page load", ":", true, types.ScreenQuery},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, mock := lastPageModel(t, 10)
			mock.RowCount = 25
			mock.Data = pageRows(5)
			nm, c := m.Update(key("G"))
			m = nm.(Model)
			if tt.afterRows {
				m, c = runCmd(t, m, c)
			}
			pending := c()
			nm, _ = m.Update(key(tt.leave))
			m = nm.(Model)
			if m.Screen != tt.want || m.Loading {
				t.Fatalf("screen=%v loading=%v", m.Screen, m.Loading)
			}
			nm, next := m.Update(pending)
			m = nm.(Model)
			if next != nil || m.Screen != tt.want || m.DataOffset != 0 || m.dataLandLast {
				t.Fatalf("screen=%v offset=%d cmd=%v", m.Screen, m.DataOffset, next != nil)
			}
		})
	}
}

func TestCancelLeftTableLoadKeepsNewLoads(t *testing.T) {
	tests := []struct {
		name    string
		from    types.Screen
		to      types.Screen
		bump    bool
		wantSeq int
	}{
		{"stays on table", types.ScreenTableData, types.ScreenTableData, false, 1},
		{"not from table", types.ScreenBrowser, types.ScreenQuery, false, 1},
		{"new load started", types.ScreenTableData, types.ScreenTableDetail, true, 2},
		{"left table", types.ScreenTableData, types.ScreenBrowser, false, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := lastPageModel(t, 10)
			m.Screen, m.contentSeq = tt.from, 1
			nm := m
			nm.Screen = tt.to
			if tt.bump {
				nm.contentSeq++
			}
			if got := m.cancelLeftTableLoad(nm).contentSeq; got != tt.wantSeq {
				t.Fatalf("seq=%d", got)
			}
		})
	}
}
