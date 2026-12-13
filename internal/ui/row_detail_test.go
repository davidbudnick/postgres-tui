package ui

import (
	"fmt"
	"sort"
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
	if hits, ranges := rowDetailMatches(rowDetailWrap{}, nil, ""); hits != nil || ranges != nil {
		t.Fatal("empty query")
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
		hits  []int
	}{
		{"nested json string", `{"id":1,"ctx":"{\"a\":[1,2]}"}`, "", []string{"{", `  "id": 1,`, `  "ctx": {`, `    "a": [`, "      1,", "      2", "    ]", "  }", "}"}, true, nil},
		{"control chars", "x\ty\r\nz\x1b", "", []string{`x\ty`, `z\x1b`}, false, nil},
		{"lone cr", "a\rb", "", []string{`a\rb`}, false, nil},
		{"plain text", "hello", "", []string{"hello"}, false, nil},
		{"search expanded", `{"ctx":"{\"plan\":\"pro\"}"}`, "pro", []string{"{", `  "ctx": {`, `    "plan": "pro"`, "  }", "}"}, true, []int{2}},
		{"search escaped", "a\tb\nc", `\t`, []string{`a\tb`, "c"}, false, []int{0}},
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
			if hits, _ := rowDetailMatches(w, []string{"v"}, tc.query); fmt.Sprint(hits) != fmt.Sprint(tc.hits) {
				t.Fatalf("hits %v", hits)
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
	lines, hits := rowDetailMatches(w, []string{"v"}, `b"`)
	if len(lines) != 1 || len(hits[lines[0]]) != 1 || lines[0] < 2 {
		t.Fatalf("wrapped json hits %v %v", lines, hits)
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
		name, text string
		ranges     [][2]int
		want       []string
	}{
		{"no ranges", `"a": 1`, nil, []string{`"a"`, "1"}},
		{"ranges", `"aXa": "a"`, [][2]int{{1, 2}, {3, 4}, {8, 9}}, []string{"X", ": "}},
		{"multibyte", `"İ"`, [][2]int{{1, 3}}, []string{"İ"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := renderJSONLine(tc.text, tc.ranges, jsonClasses(tc.text))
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

func TestFoldRanges(t *testing.T) {
	cases := []struct {
		name string
		s    string
		q    string
		want [][2]int
	}{
		{"empty query", "abc", "", nil},
		{"no hit", "abc", "x", nil},
		{"case insensitive", "aBcAbC", "abc", [][2]int{{0, 3}, {3, 6}}},
		{"non overlapping", "aaaa", "aa", [][2]int{{0, 2}, {2, 4}}},
		{"length changing fold", "İx", "x", [][2]int{{2, 3}}},
		{"length changing hit", "aİb", "i", [][2]int{{1, 3}}},
		{"cjk", "日本語", "本", [][2]int{{3, 6}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fq, _ := foldIndex(tc.q)
			got := foldRanges(tc.s, fq)
			if len(got) != len(tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %v want %v", got, tc.want)
				}
			}
		})
	}
}

func TestRowDetailMatchesAcrossWraps(t *testing.T) {
	cols := []string{"id", "body"}
	row := []string{"1", strings.Repeat("x", 6) + "abcdef" + strings.Repeat("x", 10) + "\nABCdef tail"}
	cases := []struct {
		name  string
		q     string
		lines []int
		hits  map[int][][2]int
	}{
		{"split across wrap", "abcdef", []int{1, 2, 4}, map[int][][2]int{1: {{6, 8}}, 2: {{0, 4}}, 4: {{0, 6}}}},
		{"column name", "bod", []int{1}, map[int][][2]int{}},
		{"column and value", "1", []int{0}, map[int][][2]int{0: {{0, 1}}}},
		{"spans three lines", strings.Repeat("x", 4) + "abcdef" + strings.Repeat("x", 10), []int{1, 2, 3}, map[int][][2]int{1: {{2, 8}}, 2: {{0, 8}}, 3: {{0, 6}}}},
		{"no newline crossing", "xabc", []int{1, 2}, map[int][][2]int{1: {{5, 8}}, 2: {{0, 1}}}},
	}
	w := buildRowDetailWrap(cols, row, 14)
	if w.nameW != 4 || len(w.lines) != 6 || w.lines[2].text != "cdefxxxx" {
		t.Fatalf("layout %+v", w)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines, hits := rowDetailMatches(w, cols, tc.q)
			if fmt.Sprint(lines) != fmt.Sprint(tc.lines) || fmt.Sprint(hits) != fmt.Sprint(tc.hits) {
				t.Fatalf("lines %v hits %v", lines, hits)
			}
		})
	}
}

func TestHighlightRanges(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		ranges [][2]int
		want   string
	}{
		{"none", "abc", nil, "abc"},
		{"empty text", "", nil, ""},
		{"middle", "abcde", [][2]int{{1, 3}}, "a[bc]de"},
		{"edges", "abcde", [][2]int{{0, 1}, {4, 5}}, "[a]bcd[e]"},
		{"whole", "ab", [][2]int{{0, 2}}, "[ab]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var want strings.Builder
			for i, part := range strings.Split(tc.want, "[") {
				hit, rest, ok := strings.Cut(part, "]")
				if !ok {
					hit, rest = "", part
				}
				if hit != "" {
					want.WriteString(rowDetailMatchStyle.Render(hit))
				}
				if rest != "" || i == 0 && tc.ranges == nil {
					want.WriteString(normalStyle.Render(rest))
				}
			}
			if got := highlightRanges(tc.text, tc.ranges, normalStyle); got != want.String() {
				t.Fatalf("got %q want %q", got, want.String())
			}
		})
	}
}

func TestRowDetailRelayout(t *testing.T) {
	cases := []struct {
		name  string
		keys  []string
		apply func(Model) Model
		width int
	}{
		{"resize narrower with query", []string{"/", "h", "i", "j", "a", "enter", "n", "n", "n"}, func(m Model) Model {
			nm, _ := m.Update(tea.WindowSizeMsg{Width: 70, Height: 40})
			return nm.(Model)
		}, 70},
		{"resize wider with query", []string{"/", "p", "r", "o", "enter", "N"}, func(m Model) Model {
			nm, _ := m.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
			return nm.(Model)
		}, 200},
		{"width change seen on key", []string{"/", "j", "a", "b", "enter", "n", "n"}, func(m Model) Model {
			m.Width = 90
			m, _ = rdPress(t, m, "z")
			return m
		}, 90},
		{"resize without query", []string{"G"}, func(m Model) Model {
			nm, _ := m.Update(tea.WindowSizeMsg{Width: 60, Height: 40})
			return nm.(Model)
		}, 60},
		{"same width", []string{"/", "p", "enter"}, func(m Model) Model {
			nm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
			return nm.(Model)
		}, 120},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := rdPress(t, rdTableModel(t), "enter")
			m, _ = rdPress(t, m, tc.keys...)
			before := m.rowDetail.rowDetailLayout(m.rowDetailWidth())
			pos := before.anchor(m.rowDetail.cursor)
			m = tc.apply(m)
			d := m.rowDetail
			w := d.rowDetailLayout(m.rowDetailWidth())
			if m.Width != tc.width || d.wrap.width != m.rowDetailWidth() {
				t.Fatalf("width %d wrap %d", m.Width, d.wrap.width)
			}
			lines, hits := rowDetailMatches(w, d.columns, d.query)
			if fmt.Sprint(d.matches) != fmt.Sprint(lines) || fmt.Sprint(d.hits) != fmt.Sprint(hits) {
				t.Fatalf("stale matches %v want %v", d.matches, lines)
			}
			l := w.lines[d.cursor]
			if l.seg != pos.seg || pos.off < l.off || pos.off > l.off+len(l.text) {
				t.Fatalf("cursor moved off text: %+v from %+v", l, pos)
			}
			if d.scroll < 0 || d.scroll > d.cursor || d.cursor >= d.scroll+m.rowDetailVisible() {
				t.Fatalf("scroll %d cursor %d", d.scroll, d.cursor)
			}
			if d.query != "" && !strings.Contains(m.render(), fmt.Sprintf("%d/%d", sort.SearchInts(d.matches, d.cursor+1), len(lines))) {
				t.Fatal("counter not updated")
			}
		})
	}
}

func TestRowDetailRelayoutNoop(t *testing.T) {
	cases := []struct {
		name string
		m    func(Model) Model
	}{
		{"closed", func(m Model) Model { return m }},
		{"never laid out", func(m Model) Model {
			m, _ = rdPress(t, m, "enter")
			m.Width = 80
			return m
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := tc.m(rdTableModel(t))
			got := m.relayoutRowDetail()
			if got.rowDetail.cursor != m.rowDetail.cursor || got.rowDetail.matches != nil {
				t.Fatalf("changed %+v", got.rowDetail)
			}
			if m.rowDetail.wrap != nil && m.rowDetail.wrap.lines != nil {
				t.Fatal("laid out")
			}
		})
	}
}

func TestRowDetailSkipsGrid(t *testing.T) {
	cols := make([]string, 60)
	row := make([]string, 60)
	for i := range cols {
		cols[i] = fmt.Sprintf("col_%d", i)
		row[i] = strings.Repeat("wide value ", 20)
	}
	huge := types.QueryResult{Columns: cols, Rows: make([][]string, 200)}
	for i := range huge.Rows {
		huge.Rows[i] = row
	}
	cases := []struct {
		name  string
		setup func(Model) Model
		grow  func(Model) Model
	}{
		{"table data", func(m Model) Model { return m }, func(m Model) Model {
			m.TableData = huge
			return m
		}},
		{"query results", func(m Model) Model {
			m.Screen = types.ScreenQuery
			m.QueryFocus = "results"
			m.QueryResult = m.TableData
			return m
		}, func(m Model) Model {
			m.QueryResult = huge
			return m
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			small, _ := rdPress(t, tc.setup(rdTableModel(t)), "enter")
			big := tc.grow(small)
			want := panelStyle(true, 87, 30).Render(clampLines(small.viewRowDetailContent(85, 28), 28))
			if got := big.viewContentPane(87, 30); got != want || small.viewContentPane(87, 30) != want {
				t.Fatalf("detail output differs:\n%s\nwant\n%s", got, want)
			}
			base := testing.AllocsPerRun(5, func() { _ = small.viewContentPane(87, 30) })
			grown := testing.AllocsPerRun(5, func() { _ = big.viewContentPane(87, 30) })
			if grown > base+5 {
				t.Fatalf("grid rendered while detail open: %v allocs vs %v", grown, base)
			}
			closed := big
			closed.rowDetail = rowDetail{}
			if testing.AllocsPerRun(1, func() { _ = closed.viewContentPane(87, 30) }) <= grown+50 {
				t.Fatal("huge grid too cheap to prove the skip")
			}
		})
	}
}

func TestRowDetailOtherScreensRender(t *testing.T) {
	cases := []struct {
		name   string
		screen types.Screen
	}{
		{"table detail", types.ScreenTableDetail},
		{"activity", types.ScreenActivity},
		{"server info", types.ScreenServerInfo},
		{"browser", types.ScreenBrowser},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := rdPress(t, rdTableModel(t), "enter")
			m.Screen = tc.screen
			closed := m
			closed.rowDetail = rowDetail{}
			if !m.rowDetail.open || m.viewContentPane(87, 30) != closed.viewContentPane(87, 30) {
				t.Fatal("detail leaked onto another screen")
			}
		})
	}
}
