package ui

import (
	"fmt"
	"sort"
	"strings"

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
	wrap    *rowDetailWrap
}

// rowDetailWrap caches the detail body laid out for one width.
type rowDetailWrap struct {
	width int
	nameW int
	lines []rowDetailLine
}

// rowDetailLine is one display line of the detail body.
type rowDetailLine struct {
	col   int
	first bool
	text  string
	lower string
	cls   []byte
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
			off := 0
			for _, chunk := range chunkWidth(seg, valueW) {
				l := rowDetailLine{col: i, first: first, text: chunk, lower: strings.ToLower(chunk)}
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

// rowDetailMatches lists the line indexes whose value or column name contains q.
func rowDetailMatches(w rowDetailWrap, columns []string, q string) []int {
	q = strings.ToLower(q)
	if q == "" {
		return nil
	}
	var out []int
	for i, l := range w.lines {
		if strings.Contains(l.lower, q) || l.first && strings.Contains(strings.ToLower(columns[l.col]), q) {
			out = append(out, i)
		}
	}
	return out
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
	d.matches = rowDetailMatches(d.rowDetailLayout(m.rowDetailWidth()), d.columns, d.query)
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
	d := &m.rowDetail
	if d.typing {
		switch key {
		case "esc":
			d.typing, d.query, d.matches = false, "", nil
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
		d.typing, d.query, d.matches, d.from = true, "", nil, d.cursor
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

// highlightMatches renders text with base, marking each case-insensitive hit of q (already lowered) in the match style.
func highlightMatches(text, lower, q string, base lipgloss.Style) string {
	if q == "" || len(lower) != len(text) {
		return base.Render(text)
	}
	var b strings.Builder
	for {
		i := strings.Index(lower, q)
		if i < 0 {
			break
		}
		if i > 0 {
			b.WriteString(base.Render(text[:i]))
		}
		b.WriteString(rowDetailMatchStyle.Render(text[i : i+len(q)]))
		text, lower = text[i+len(q):], lower[i+len(q):]
	}
	if text != "" {
		b.WriteString(base.Render(text))
	}
	return b.String()
}

// renderJSONLine renders a JSON display line with token colors, marking each hit of q (already lowered).
func renderJSONLine(text, lower, q string, cls []byte) string {
	hit := make([]bool, len(text))
	if q != "" && len(lower) == len(text) {
		for i := strings.Index(lower, q); i >= 0; {
			for k := i; k < i+len(q); k++ {
				hit[k] = true
			}
			next := strings.Index(lower[i+len(q):], q)
			if next < 0 {
				break
			}
			i += len(q) + next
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
	q := strings.ToLower(d.query)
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
		b.WriteString(highlightMatches(name, strings.ToLower(name), q, nameStyle))
		b.WriteString(valueStyle.Render("  "))
		if l.cls != nil && i != d.cursor {
			b.WriteString(renderJSONLine(l.text, l.lower, q, l.cls))
		} else {
			b.WriteString(highlightMatches(l.text, l.lower, q, valueStyle))
		}
		if i == d.cursor {
			b.WriteString(selectedStyle.Render(strings.Repeat(" ", max(width-w.nameW-2-displayWidth(l.text), 0))))
		}
		b.WriteByte('\n')
	}
	return b.String()
}
