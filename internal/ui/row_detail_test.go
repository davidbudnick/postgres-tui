package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/davidbudnick/postgres-tui/internal/types"
)

func rdKey(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "ctrl+u":
		return tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	}
	return tea.KeyPressMsg{Text: s, Code: []rune(s)[0]}
}

func rdPress(t *testing.T, m Model, keys ...string) (Model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		var nm tea.Model
		nm, cmd = m.Update(rdKey(k))
		m = nm.(Model)
	}
	return m, cmd
}

func rdTableModel(t *testing.T) Model {
	t.Helper()
	m := testModel(t)
	m.Screen = types.ScreenTableData
	m.Focus = focusContent
	long := strings.Repeat("abcdefghij", 30)
	m.TableData = types.QueryResult{
		Columns: []string{"id", "email", "metadata", "notes", "missing"},
		Rows: [][]string{
			{"1", "a@x.io", "{}", "", ""},
			{"2", "b@x.io", "{\n  \"plan\": \"pro\",\r\n\t\"Pro\": true\n}", long + "\n\nend pro"},
		},
	}
	m.DataCursor = 1
	m.DataOffset = 10
	return m
}

func TestRowDetailOpen(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(Model) Model
		open   bool
		title  string
		index  int
		total  int
		screen types.Screen
	}{
		{"table data with object", func(m Model) Model {
			m.CurrentObject = &types.SchemaObject{Schema: "public", Name: "users", Kind: types.ObjectTable, RowEstimate: 500}
			return m
		}, true, "public.users", 12, 500, types.ScreenTableData},
		{"table data without object", func(m Model) Model { return m }, true, "Data", 12, 12, types.ScreenTableData},
		{"table data empty", func(m Model) Model {
			m.TableData = types.QueryResult{Columns: []string{"id"}}
			return m
		}, false, "", 0, 0, types.ScreenTableData},
		{"query results", func(m Model) Model {
			m.Screen = types.ScreenQuery
			m.QueryFocus = "results"
			m.QueryResult = m.TableData
			return m
		}, true, "Query result", 2, 2, types.ScreenQuery},
		{"query results empty", func(m Model) Model {
			m.Screen = types.ScreenQuery
			m.QueryFocus = "results"
			return m
		}, false, "", 0, 0, types.ScreenQuery},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := rdPress(t, tc.setup(rdTableModel(t)), "enter")
			d := m.rowDetail
			if d.open != tc.open || d.title != tc.title || d.index != tc.index || d.total != tc.total {
				t.Fatalf("got %+v", d)
			}
			if tc.open && (d.screen != tc.screen || !m.rowDetailActive()) {
				t.Fatalf("screen %v", d.screen)
			}
		})
	}
}

func TestRowDetailKeys(t *testing.T) {
	cases := []struct {
		name   string
		keys   []string
		cursor int
		typing bool
		query  string
		hits   int
		open   bool
	}{
		{"down up", []string{"j", "j", "k"}, 1, false, "", 0, true},
		{"up at top", []string{"up"}, 0, false, "", 0, true},
		{"bottom then top", []string{"G", "g"}, 0, false, "", 0, true},
		{"bottom", []string{"G"}, 12, false, "", 0, true},
		{"page down up", []string{"pgdown", "ctrl+u"}, 0, false, "", 0, true},
		{"search jumps", []string{"/", "p", "r", "o"}, 3, true, "pro", 3, true},
		{"search space text", []string{"/", "e", "n", "d", " "}, 11, true, "end ", 1, true},
		{"search backspace", []string{"/", "p", "x", "backspace"}, 3, true, "p", 3, true},
		{"search backspace empty", []string{"/", "backspace"}, 0, true, "", 0, true},
		{"search no hits", []string{"j", "/", "z", "z"}, 1, true, "zz", 0, true},
		{"search ignores nav", []string{"/", "up"}, 0, true, "", 0, true},
		{"search enter next", []string{"/", "p", "r", "o", "enter", "n"}, 4, false, "pro", 3, true},
		{"next wraps", []string{"/", "p", "r", "o", "enter", "N", "N"}, 4, false, "pro", 3, true},
		{"prev from first", []string{"/", "p", "r", "o", "enter", "N"}, 11, false, "pro", 3, true},
		{"next without hits", []string{"n"}, 0, false, "", 0, true},
		{"search column name", []string{"/", "e", "m", "a", "i", "l", "enter"}, 1, false, "email", 1, true},
		{"esc closes search", []string{"/", "p", "esc"}, 3, false, "", 0, true},
		{"esc returns to grid", []string{"/", "p", "esc", "esc"}, 0, false, "", 0, false},
		{"other key ignored", []string{"z"}, 0, false, "", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := rdPress(t, rdTableModel(t), "enter")
			m, _ = rdPress(t, m, tc.keys...)
			d := m.rowDetail
			if d.cursor != tc.cursor || d.typing != tc.typing || d.query != tc.query || len(d.matches) != tc.hits || d.open != tc.open {
				t.Fatalf("cursor=%d typing=%v query=%q hits=%v open=%v", d.cursor, d.typing, d.query, d.matches, d.open)
			}
			if d.open && m.typingContext() != tc.typing {
				t.Fatalf("typingContext=%v", m.typingContext())
			}
		})
	}
}

func TestRowDetailCopy(t *testing.T) {
	cases := []struct {
		name string
		cmds bool
		want bool
	}{
		{"with commands", true, true},
		{"without commands", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := rdPress(t, rdTableModel(t), "enter", "j", "j")
			if !tc.cmds {
				m.Cmds = nil
			}
			_, cmd := rdPress(t, m, "y")
			if (cmd != nil) != tc.want {
				t.Fatalf("cmd=%v", cmd != nil)
			}
		})
	}
}

func TestRowDetailView(t *testing.T) {
	cases := []struct {
		name string
		keys []string
		want []string
	}{
		{"plain", nil, []string{"row 12 of 12", "metadata", "\"plan\"", "end pro", "search", "copy"}},
		{"typing", []string{"/", "p", "r", "o"}, []string{"/pro▏", "1/3"}},
		{"query kept", []string{"/", "p", "r", "o", "enter", "n"}, []string{"/pro", "2/3"}},
		{"no hits", []string{"/", "z", "z", "enter"}, []string{"0/0"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := rdPress(t, rdTableModel(t), "enter")
			m, _ = rdPress(t, m, tc.keys...)
			out := m.render()
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Fatalf("missing %q in\n%s", w, out)
				}
			}
		})
	}
}

func TestRowDetailClosedByReload(t *testing.T) {
	cases := []struct {
		name string
		run  func(Model) Model
	}{
		{"table data loaded", func(m Model) Model {
			nm, _ := m.applyTableData(types.TableDataLoadedMsg{Result: m.TableData})
			return nm.(Model)
		}},
		{"query opened", func(m Model) Model {
			nm, _ := m.openQuery()
			return nm.(Model)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := rdPress(t, rdTableModel(t), "enter")
			if m = tc.run(m); m.rowDetail.open {
				t.Fatal("still open")
			}
		})
	}
}

func TestRowDetailHelpers(t *testing.T) {
	if rowCell([]string{"a"}, 3) != "" {
		t.Fatal("rowCell")
	}
	if rowDetailMatches(rowDetailWrap{}, nil, "") != nil {
		t.Fatal("empty query")
	}
	if got := highlightMatches("İx", "i̇x", "x", normalStyle); !strings.Contains(got, "İx") {
		t.Fatalf("mismatch %q", got)
	}
	if got := highlightMatches("ab", "ab", "b", normalStyle); !strings.Contains(got, "a") {
		t.Fatalf("highlight %q", got)
	}
	scrolls := []struct{ cursor, scroll, total, visible, want int }{
		{0, 5, 20, 5, 0},
		{12, 0, 20, 5, 8},
		{3, 2, 20, 5, 2},
		{1, 0, 2, 5, 0},
	}
	for _, s := range scrolls {
		if got := rowDetailScroll(s.cursor, s.scroll, s.total, s.visible); got != s.want {
			t.Fatalf("scroll %+v got %d", s, got)
		}
	}
	d := rowDetail{columns: []string{"a"}, row: []string{"x"}}
	if w := d.rowDetailLayout(40); len(w.lines) != 1 || w.width != 40 {
		t.Fatalf("no cache layout %+v", w)
	}
	d.wrap = &rowDetailWrap{}
	first := d.rowDetailLayout(40)
	d.row[0] = "changed"
	if again := d.rowDetailLayout(40); again.lines[0].text != first.lines[0].text {
		t.Fatal("cache not reused")
	}
	if again := d.rowDetailLayout(50); again.lines[0].text != "changed" {
		t.Fatal("cache not rebuilt on width change")
	}
}

func TestRowDetailJSON(t *testing.T) {
	cases := []struct {
		name  string
		value string
		query string
		lines []string
		json  bool
	}{
		{"nested json string", `{"id":1,"ctx":"{\"a\":[1,2]}"}`, "", []string{"{", `  "id": 1,`, `  "ctx": {`, `    "a": [`, "      1,", "      2", "    ]", "  }", "}"}, true},
		{"control chars", "x\ty\r\nz\x1b", "", []string{`x\ty`, `z\x1b`}, false},
		{"lone cr", "a\rb", "", []string{`a\rb`}, false},
		{"plain text", "hello", "", []string{"hello"}, false},
		{"search expanded", `{"ctx":"{\"plan\":\"pro\"}"}`, "pro", []string{"{", `  "ctx": {`, `    "plan": "pro"`, "  }", "}"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := buildRowDetailWrap([]string{"v"}, []string{tc.value}, 200)
			var got []string
			for _, l := range w.lines {
				got = append(got, l.text)
				if (l.cls != nil) != tc.json {
					t.Fatalf("cls=%v on %q", l.cls, l.text)
				}
			}
			if strings.Join(got, "\n") != strings.Join(tc.lines, "\n") {
				t.Fatalf("got %q", got)
			}
			if tc.query != "" {
				hits := rowDetailMatches(w, []string{"v"}, tc.query)
				if len(hits) != 1 || hits[0] != 2 {
					t.Fatalf("hits %v", hits)
				}
			}
		})
	}
}

func TestChunkWidth(t *testing.T) {
	cases := []struct {
		name string
		in   string
		n    int
		want []string
	}{
		{"empty", "", 4, []string{""}},
		{"ascii", "abcdefg", 3, []string{"abc", "def", "g"}},
		{"accented", "héllo", 2, []string{"hé", "ll", "o"}},
		{"cjk", "日本語テキスト", 4, []string{"日本", "語テ", "キス", "ト"}},
		{"cjk odd width", "日本語", 3, []string{"日", "本", "語"}},
		{"mixed", "a日b本", 3, []string{"a日", "b本"}},
		{"emoji", "😀😀x", 3, []string{"😀", "😀x"}},
		{"narrower than rune", "日本", 1, []string{"日", "本"}},
		{"zero width", "x", 0, []string{"x"}},
		{"combining stays", "abéc", 3, []string{"abé", "c"}},
		{"zwj sequence stays", "a👩‍💻b", 3, []string{"a👩‍💻", "b"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := chunkWidth(tc.in, tc.n)
			if strings.Join(got, "|") != strings.Join(tc.want, "|") || len(got) != len(tc.want) {
				t.Fatalf("got %q want %q", got, tc.want)
			}
			if strings.Join(got, "") != tc.in {
				t.Fatalf("lost text %q", got)
			}
			for _, c := range got {
				if displayWidth(c) > max(tc.n, 2) {
					t.Fatalf("chunk %q wider than %d", c, tc.n)
				}
			}
		})
	}
}

func TestRowDetailJSONWrapAndView(t *testing.T) {
	long := `{"k":"` + strings.Repeat("ab", 40) + `"}`
	w := buildRowDetailWrap([]string{"v"}, []string{long}, 40)
	for _, l := range w.lines {
		if len(l.cls) != len(l.text) {
			t.Fatalf("cls misaligned %q", l.text)
		}
	}
	m, _ := rdPress(t, rdTableModel(t), "enter")
	m.rowDetail.row = []string{"1", "a@x.io", `{"plan":"pro","n":null}`, "", ""}
	m.rowDetail.wrap = &rowDetailWrap{}
	m, _ = rdPress(t, m, "/", "p", "r", "o", "enter")
	out := m.render()
	if !strings.Contains(out, "plan") || !strings.Contains(out, "null") {
		t.Fatalf("missing json in\n%s", out)
	}
}

func TestRenderJSONLine(t *testing.T) {
	cases := []struct {
		name, text, q string
		lower         string
		want          []string
	}{
		{"no query", `"a": 1`, "", `"a": 1`, []string{`"a"`, "1"}},
		{"hits", `"aXa": "a"`, "a", `"axa": "a"`, []string{"X", ": "}},
		{"length mismatch", `"İ"`, "i", `"i̇"`, []string{"İ"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := renderJSONLine(tc.text, tc.lower, tc.q, jsonClasses(tc.text))
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Fatalf("missing %q in %q", w, got)
				}
			}
		})
	}
}

func TestRowDetailWrapWide(t *testing.T) {
	cases := []struct {
		name  string
		value string
		lines int
		json  bool
	}{
		{"plain", strings.Repeat("日", 20), 3, false},
		{"json", `{"k":"` + strings.Repeat("日", 20) + `"}`, 5, true},
		{"escaped", strings.Repeat("日\t", 6), 2, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := buildRowDetailWrap([]string{"v"}, []string{tc.value}, 20)
			for _, l := range w.lines {
				if displayWidth(l.text) > 20-w.nameW-2 {
					t.Fatalf("line %q wider than value column", l.text)
				}
				if tc.json && len(l.cls) != len(l.text) {
					t.Fatalf("cls misaligned %q", l.text)
				}
			}
			if len(w.lines) != tc.lines {
				t.Fatalf("lines %d", len(w.lines))
			}
		})
	}
}
