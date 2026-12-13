package ui

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/davidbudnick/postgres-tui/internal/types"
)

// rowDetailNameMax caps the column-name gutter width in the row detail view.
const rowDetailNameMax = 24

// rowDetailMatchStyle highlights search hits in the row detail view.
var rowDetailMatchStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("16")).Background(lipgloss.Color(colorYellow))

// JSON token classes tagged by jsonClasses.
const (
	jsonPunct = iota
	jsonKey
	jsonString
	jsonNumber
	jsonBool
	jsonNull
)

// rowDetailJSONStyles colors each JSON token class in the row detail view.
var rowDetailJSONStyles = [...]lipgloss.Style{typeJSONStyle, schemaNameStyle, typeTextStyle, typeIntStyle, typeBoolStyle, nullCellStyle}

// rowDetail holds the open row detail view for one grid row.
type rowDetail struct {
	open    bool
	screen  types.Screen
	title   string
	columns []string
	row     []string
	styles  []lipgloss.Style
	index   int
	total   int
	cursor  int
	scroll  int
	typing  bool
	query   string
	from    int
	matches []int
	hits    map[int][][2]int
	wrap    *rowDetailWrap
}

// rowDetailWrap caches the detail body laid out for one width.
type rowDetailWrap struct {
	width int
	nameW int
	lines []rowDetailLine
	segs  []rowDetailSeg
}

// rowDetailSeg is one newline-separated piece of a value and the first line it wraps onto.
type rowDetailSeg struct {
	text string
	line int
}

// rowDetailLine is one display line of the detail body, a slice of segment seg starting at byte off.
type rowDetailLine struct {
	col   int
	first bool
	text  string
	seg   int
	off   int
	cls   []byte
}

// rowDetailPos anchors a display position to a byte offset within a segment so it survives rewrapping.
type rowDetailPos struct {
	seg int
	off int
}

// openRowDetail opens the row detail view for row index of total in the current screen.
func (m Model) openRowDetail(title string, columns, row []string, index, total int) Model {
	styles := make([]lipgloss.Style, len(columns))
	for i := range columns {
		styles[i] = cellValueStyle(rowCell(row, i))
	}
	m.rowDetail = rowDetail{
		open:    true,
		screen:  m.Screen,
		title:   title,
		columns: columns,
		row:     row,
		styles:  styles,
		index:   index,
		total:   total,
		wrap:    &rowDetailWrap{},
	}
	return m
}

// rowCell returns the cell at i or empty when the row is short.
func rowCell(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

// rowDetailActive reports whether the row detail view is showing on the current screen.
func (m Model) rowDetailActive() bool {
	return m.rowDetail.open && m.rowDetail.screen == m.Screen
}

// rowDetailWidth is the content width the row detail body is laid out for.
func (m Model) rowDetailWidth() int {
	_, cw := m.workspaceWidths()
	return cw - 2
}

// rowDetailVisible is how many body lines fit on screen for paging.
func (m Model) rowDetailVisible() int {
	return max(m.Height-10, 3)
}

// rowDetailLayout returns the body lines for width, reusing the cached layout when the width is unchanged.
func (d rowDetail) rowDetailLayout(width int) rowDetailWrap {
	if d.wrap != nil && d.wrap.width == width && d.wrap.lines != nil {
		return *d.wrap
	}
	w := buildRowDetailWrap(d.columns, d.row, width)
	if d.wrap != nil {
		*d.wrap = w
	}
	return w
}

// buildRowDetailWrap splits every value into lines that fit beside the column-name gutter.
func buildRowDetailWrap(columns, row []string, width int) rowDetailWrap {
	nameW := 1
	for _, c := range columns {
		nameW = max(nameW, displayWidth(c))
	}
	nameW = min(nameW, rowDetailNameMax, max(width/3, 1))
	valueW := max(width-nameW-2, 8)
	w := rowDetailWrap{width: width, nameW: nameW, lines: []rowDetailLine{}}
	for i := range columns {
		v := rowCell(row, i)
		if v == "" {
			v = "NULL"
		}
		v, isJSON := indentJSONText(v)
		first := true
		for _, seg := range strings.Split(strings.ReplaceAll(v, "\r\n", "\n"), "\n") {
			seg = escapeControl(seg)
			var cls []byte
			if isJSON {
				cls = jsonClasses(seg)
			}
			w.segs = append(w.segs, rowDetailSeg{text: seg, line: len(w.lines)})
			off := 0
			for _, chunk := range chunkWidth(seg, valueW) {
				l := rowDetailLine{col: i, first: first, text: chunk, seg: len(w.segs) - 1, off: off}
				if cls != nil {
					l.cls = cls[off : off+len(chunk)]
				}
				off += len(chunk)
				w.lines = append(w.lines, l)
				first = false
			}
		}
	}
	return w
}

// chunkWidth splits s into pieces at most n cells wide, keeping one empty piece for an empty string.
func chunkWidth(s string, n int) []string {
	out := []string{}
	start, w, prev := 0, 0, rune(0)
	for i, r := range s {
		rw := displayWidth(string(r))
		if i > start && rw > 0 && prev != '\u200d' && w+rw > n {
			out = append(out, s[start:i])
			start, w = i, 0
		}
		w += rw
		prev = r
	}
	return append(out, s[start:])
}

// foldIndex lowercases s rune by rune and maps each byte of the result, plus its end, back to a byte offset in s.
func foldIndex(s string) (string, []int) {
	var b strings.Builder
	idx := make([]int, 0, len(s)+1)
	for i, r := range s {
		n := b.Len()
		b.WriteRune(unicode.ToLower(r))
		for range b.Len() - n {
			idx = append(idx, i)
		}
	}
	return b.String(), append(idx, len(s))
}

// foldRanges returns the byte ranges of s holding each non-overlapping case-insensitive hit of the folded query fq.
func foldRanges(s, fq string) [][2]int {
	if fq == "" {
		return nil
	}
	lower, idx := foldIndex(s)
	var out [][2]int
	for at := 0; ; {
		i := strings.Index(lower[at:], fq)
		if i < 0 {
			return out
		}
		out = append(out, [2]int{idx[at+i], idx[at+i+len(fq)]})
		at += i + len(fq)
	}
}

// rowDetailMatches searches whole value segments and column names for q, returning the sorted lines hit and the value byte ranges to mark per line.
func rowDetailMatches(w rowDetailWrap, columns []string, q string) ([]int, map[int][][2]int) {
	fq, _ := foldIndex(q)
	if fq == "" {
		return nil, nil
	}
	hits := map[int][][2]int{}
	for si, s := range w.segs {
		j := s.line
		for _, r := range foldRanges(s.text, fq) {
			for j+1 < len(w.lines) && w.lines[j+1].seg == si && w.lines[j+1].off <= r[0] {
				j++
			}
			for k := j; k < len(w.lines) && w.lines[k].seg == si && w.lines[k].off < r[1]; k++ {
				l := w.lines[k]
				hits[k] = append(hits[k], [2]int{max(r[0], l.off) - l.off, min(r[1], l.off+len(l.text)) - l.off})
			}
		}
	}
	var out []int
	for i, l := range w.lines {
		if hits[i] != nil || l.first && foldRanges(columns[l.col], fq) != nil {
			out = append(out, i)
		}
	}
	return out, hits
}

// anchor returns the segment position shown at line i, clamped to the layout.
func (w rowDetailWrap) anchor(i int) rowDetailPos {
	l := w.lines[clamp(i, 0, len(w.lines)-1)]
	return rowDetailPos{seg: l.seg, off: l.off}
}

// lineAt returns the line that shows segment position p.
func (w rowDetailWrap) lineAt(p rowDetailPos) int {
	j := w.segs[p.seg].line
	for j+1 < len(w.lines) && w.lines[j+1].seg == p.seg && w.lines[j+1].off <= p.off {
		j++
	}
	return j
}

// relayoutRowDetail rewraps the row detail for the current width, keeping cursor, scroll, search origin and matches on the same text.
func (m Model) relayoutRowDetail() Model {
	d := &m.rowDetail
	width := m.rowDetailWidth()
	if !d.open || len(d.wrap.lines) == 0 || d.wrap.width == width {
		return m
	}
	old := *d.wrap
	cursor, scroll, from := old.anchor(d.cursor), old.anchor(d.scroll), old.anchor(d.from)
	w := d.rowDetailLayout(width)
	d.cursor, d.scroll, d.from = w.lineAt(cursor), w.lineAt(scroll), w.lineAt(from)
	d.matches, d.hits = rowDetailMatches(w, d.columns, d.query)
	return m.moveRowDetail(d.cursor)
}

// rowDetailScroll returns a scroll offset that keeps cursor inside a window of visible lines.
func rowDetailScroll(cursor, scroll, total, visible int) int {
	if cursor < scroll {
		scroll = cursor
	}
	if cursor >= scroll+visible {
		scroll = cursor - visible + 1
	}
	return clamp(scroll, 0, max(total-visible, 0))
}

// moveRowDetail sets the cursor to line, clamped, and scrolls it into view.
func (m Model) moveRowDetail(line int) Model {
	total := len(m.rowDetail.rowDetailLayout(m.rowDetailWidth()).lines)
	m.rowDetail.cursor = clamp(line, 0, max(total-1, 0))
	m.rowDetail.scroll = rowDetailScroll(m.rowDetail.cursor, m.rowDetail.scroll, total, m.rowDetailVisible())
	return m
}

// searchRowDetail recomputes matches for the live query and jumps to the first one from where the search began.
func (m Model) searchRowDetail() Model {
	d := &m.rowDetail
	d.matches, d.hits = rowDetailMatches(d.rowDetailLayout(m.rowDetailWidth()), d.columns, d.query)
	if len(d.matches) == 0 {
		return m.moveRowDetail(d.from)
	}
	i := sort.SearchInts(d.matches, d.from) % len(d.matches)
	return m.moveRowDetail(d.matches[i])
}

// jumpRowDetailMatch moves to the next (dir 1) or previous (dir -1) match, wrapping around.
func (m Model) jumpRowDetailMatch(dir int) Model {
	hits := m.rowDetail.matches
	if len(hits) == 0 {
		return m
	}
	i := sort.SearchInts(hits, m.rowDetail.cursor+1)
	if dir < 0 {
		i = sort.SearchInts(hits, m.rowDetail.cursor) - 1
	}
	i = (i + len(hits)) % len(hits)
	return m.moveRowDetail(hits[i])
}

// keysRowDetail handles keys while the row detail view is open.
func (m Model) keysRowDetail(key string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m = m.relayoutRowDetail()
	d := &m.rowDetail
	if d.typing {
		switch key {
		case "esc":
			d.typing, d.query, d.matches, d.hits = false, "", nil, nil
		case "enter":
			d.typing = false
		case "backspace":
			if r := []rune(d.query); len(r) > 0 {
				d.query = string(r[:len(r)-1])
				return m.searchRowDetail(), nil
			}
		default:
			if msg.Text != "" {
				d.query += msg.Text
				return m.searchRowDetail(), nil
			}
		}
		return m, nil
	}
	page := m.rowDetailVisible()
	switch key {
	case "esc":
		m.rowDetail = rowDetail{}
	case "j", "down":
		return m.moveRowDetail(d.cursor + 1), nil
	case "k", "up":
		return m.moveRowDetail(d.cursor - 1), nil
	case "ctrl+d", "pgdown":
		return m.moveRowDetail(d.cursor + page), nil
	case "ctrl+u", "pgup":
		return m.moveRowDetail(d.cursor - page), nil
	case "g", "home":
		return m.moveRowDetail(0), nil
	case "G", "end":
		return m.moveRowDetail(len(d.rowDetailLayout(m.rowDetailWidth()).lines) - 1), nil
	case "/":
		d.typing, d.query, d.matches, d.hits, d.from = true, "", nil, nil, d.cursor
	case "n":
		return m.jumpRowDetailMatch(1), nil
	case "N":
		return m.jumpRowDetailMatch(-1), nil
	case "y":
		if m.Cmds != nil {
			lines := d.rowDetailLayout(m.rowDetailWidth()).lines
			return m, m.Cmds.CopyToClipboard(rowCell(d.row, lines[clamp(d.cursor, 0, len(lines)-1)].col))
		}
	}
	return m, nil
}

// highlightRanges renders text with base, marking the sorted byte ranges in the match style.
func highlightRanges(text string, ranges [][2]int, base lipgloss.Style) string {
	var b strings.Builder
	at := 0
	for _, r := range ranges {
		if r[0] > at {
			b.WriteString(base.Render(text[at:r[0]]))
		}
		b.WriteString(rowDetailMatchStyle.Render(text[r[0]:r[1]]))
		at = r[1]
	}
	if at < len(text) || at == 0 {
		b.WriteString(base.Render(text[at:]))
	}
	return b.String()
}

// renderJSONLine renders a JSON display line with token colors, marking the byte ranges in the match style.
func renderJSONLine(text string, ranges [][2]int, cls []byte) string {
	hit := make([]bool, len(text))
	for _, r := range ranges {
		for k := r[0]; k < r[1]; k++ {
			hit[k] = true
		}
	}
	var b strings.Builder
	for i := 0; i < len(text); {
		j := i + 1
		for j < len(text) && cls[j] == cls[i] && hit[j] == hit[i] {
			j++
		}
		st := rowDetailJSONStyles[cls[i]]
		if hit[i] {
			st = rowDetailMatchStyle
		}
		b.WriteString(st.Render(text[i:j]))
		i = j
	}
	return b.String()
}

// viewRowDetailContent renders the visible window of the row detail view.
func (m Model) viewRowDetailContent(width, height int) string {
	d := m.rowDetail
	w := d.rowDetailLayout(width)
	var b strings.Builder
	b.WriteString(headerStyle.Render(truncate(d.title, max(width-40, 8))))
	b.WriteString("  ")
	b.WriteString(tabActiveStyle.Render("Row"))
	b.WriteString(dimStyle.Render(fmt.Sprintf("  row %d of %d", d.index, d.total)))
	if d.query != "" {
		b.WriteString(dimStyle.Render("  ·  "))
		b.WriteString(accentStyle.Render(fmt.Sprintf("%d/%d", sort.SearchInts(d.matches, d.cursor+1), len(d.matches))))
	}
	b.WriteByte('\n')
	switch {
	case d.typing:
		b.WriteString(searchBarActiveStyle.Render(padRight("/"+d.query+"▏", width)))
	case d.query != "":
		b.WriteString(searchBarStyle.Render(padRight("/"+d.query, width)))
	default:
		b.WriteString(gridSepStyle.Render(strings.Repeat("─", width)))
	}
	b.WriteByte('\n')

	visible := max(height-2, 1)
	scroll := rowDetailScroll(d.cursor, d.scroll, len(w.lines), visible)
	q, _ := foldIndex(d.query)
	for i := scroll; i < min(scroll+visible, len(w.lines)); i++ {
		l := w.lines[i]
		name := strings.Repeat(" ", w.nameW)
		if l.first {
			name = padRight(d.columns[l.col], w.nameW)
		}
		nameStyle, valueStyle := keyStyle, d.styles[l.col]
		if i == d.cursor {
			nameStyle, valueStyle = selectedStyle, selectedStyle
		}
		b.WriteString(highlightRanges(name, foldRanges(name, q), nameStyle))
		b.WriteString(valueStyle.Render("  "))
		if l.cls != nil && i != d.cursor {
			b.WriteString(renderJSONLine(l.text, d.hits[i], l.cls))
		} else {
			b.WriteString(highlightRanges(l.text, d.hits[i], valueStyle))
		}
		if i == d.cursor {
			b.WriteString(selectedStyle.Render(strings.Repeat(" ", max(width-w.nameW-2-displayWidth(l.text), 0))))
		}
		b.WriteByte('\n')
	}
	return b.String()
}
