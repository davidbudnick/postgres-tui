package ui

import (
	"hash/fnv"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// segmentPalette is the rainbow of 256-color codes name segments take: red, orange, yellow, green, teal, blue, violet, magenta.
var segmentPalette = []string{"203", "208", "220", "113", "44", "75", "141", "207"}

// idColor is the one palette color every id segment shares.
var idColor = segmentPalette[1]

// nameColors are the palette colors left for named segments, hashed by segment text.
var nameColors = slices.Delete(slices.Clone(segmentPalette), 1, 2)

// nameSeparators are the bytes that split object names into colored segments.
const nameSeparators = "_."

// isIDSegment reports whether seg looks like an id: all digits, a hex id, or a long token with digits.
func isIDSegment(seg string) bool {
	n := len(seg)
	if n > 2 && seg[0] == '{' && seg[n-1] == '}' {
		return true
	}
	digits, hex, token := 0, true, true
	for i := 0; i < n; i++ {
		switch b := seg[i]; {
		case b >= '0' && b <= '9':
			digits++
		case b >= 'a' && b <= 'f', b >= 'A' && b <= 'F':
		case b >= 'g' && b <= 'z', b >= 'G' && b <= 'Z', b == '-', b == '_':
			hex = false
		default:
			hex, token = false, false
		}
	}
	return digits > 0 && (digits == n || hex && n >= 8 || token && n >= 16)
}

// segmentColor returns the shared id color for id segments and a palette color hashed from the text for names.
func segmentColor(seg string) string {
	if isIDSegment(seg) {
		return idColor
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(seg))
	return nameColors[h.Sum64()%uint64(len(nameColors))]
}

// splitName cuts s into its segments and the separators between them.
func splitName(s string) (segs, seps []string) {
	start := 0
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(nameSeparators, s[i]) >= 0 {
			segs = append(segs, s[start:i])
			seps = append(seps, s[i:i+1])
			start = i + 1
		}
	}
	return append(segs, s[start:]), seps
}

// paintName truncates name to width display cells and colors each segment by its full text over base, separators dim.
func paintName(base lipgloss.Style, name string, width int) string {
	if width <= 0 {
		return ""
	}
	cut, ell := truncate(name, width), ""
	if cut != name {
		cut, ell = strings.TrimSuffix(cut, "…"), "…"
	}
	dim := base.Foreground(lipgloss.Color(colorDim))
	full, _ := splitName(name)
	segs, seps := splitName(cut)
	var b strings.Builder
	for j, s := range segs {
		if j > 0 {
			b.WriteString(dim.Render(seps[j-1]))
		}
		if s != "" {
			b.WriteString(base.Foreground(lipgloss.Color(segmentColor(full[j]))).Render(s))
		}
	}
	if ell != "" {
		b.WriteString(dim.Render(ell))
	}
	return b.String()
}

// paintNameCell paints name cut to width and pads it with base to exactly width cells.
func paintNameCell(base lipgloss.Style, name string, width int) string {
	s := paintName(base, name, width)
	return s + base.Render(strings.Repeat(" ", max(width-lipgloss.Width(s), 0)))
}

// underlineName renders line in style with the first occurrence of name underlined.
func underlineName(style lipgloss.Style, line, name string) string {
	i := strings.Index(line, name)
	if name == "" || i < 0 {
		return style.Render(line)
	}
	return style.Render(line[:i]) + style.Underline(true).Render(name) + style.Render(line[i+len(name):])
}
