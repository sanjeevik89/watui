package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// The layout measures text the way per-code-point terminals do (ChromeOS
// Terminal, xterm.js): every rune has its own wcwidth, and escape sequences
// take no room. Grapheme-aware terminals draw some clusters narrower (Indic and
// Thai vowel signs, flags), which only leaves a line a cell short; measuring
// any narrower than this lets a line overflow, wrap, and push every row below
// it down a line, which garbles the whole screen.
//
// x/ansi's TruncateWc counts whole clusters, so it disagrees with
// StringWidthWc on those scripts; cutCells and cutCellsLeft count exactly what
// cellWidth counts.

// cellWidth is the number of terminal cells s takes, ignoring escape sequences.
func cellWidth(s string) int {
	w := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			i = escapeEnd(s, i)
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		w += runeCells(r)
		i += size
	}
	return w
}

// runeCells is the width of one rune: its wcwidth, except that each regional
// indicator (a flag is two of them) counts two cells. Terminals disagree on
// those (one cell each, two each, or two per flag); taking the widest means a
// flag can only leave a line short, never make it wrap.
func runeCells(r rune) int {
	if r >= 0x1f1e6 && r <= 0x1f1ff {
		return 2
	}
	return ansi.StringWidthWc(string(r))
}

// escapeEnd returns the index just past the escape sequence starting at s[i].
func escapeEnd(s string, i int) int {
	if i+1 >= len(s) {
		return len(s)
	}
	switch s[i+1] {
	case '[': // CSI: parameters, then a final byte in 0x40–0x7e
		for j := i + 2; j < len(s); j++ {
			if s[j] >= 0x40 && s[j] <= 0x7e {
				return j + 1
			}
		}
		return len(s)
	case ']', 'P', '_', '^': // OSC, DCS, APC, PM: up to BEL or ST
		for j := i + 2; j < len(s); j++ {
			if s[j] == 0x07 {
				return j + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
		}
		return len(s)
	default:
		return i + 2
	}
}

// cutCells cuts s to at most n cells, ending with tail when it had to cut.
// Escape sequences after the cut are kept, so styles are still reset.
func cutCells(s string, n int, tail string) string {
	if cellWidth(s) <= n {
		return s
	}
	limit := n - cellWidth(tail)
	if limit < 0 {
		limit, tail = max(0, n), ""
	}
	var b strings.Builder
	b.Grow(len(s) + len(tail))
	w, cut := 0, false
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			j := escapeEnd(s, i)
			b.WriteString(s[i:j])
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if !cut {
			if rw := runeCells(r); w+rw <= limit {
				b.WriteString(s[i : i+size])
				w += rw
			} else {
				cut = true
				b.WriteString(tail)
			}
		}
		i += size
	}
	return b.String()
}

// cutCellsLeft drops the first n cells of s. A wide rune split by the cut
// becomes spaces, so what follows stays in its column. Escape sequences in the
// dropped part are kept, so the remaining text keeps its style.
func cutCellsLeft(s string, n int) string {
	if n <= 0 {
		return s
	}
	var b strings.Builder
	w := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			j := escapeEnd(s, i)
			b.WriteString(s[i:j])
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if w >= n {
			b.WriteString(s[i:])
			break
		}
		rw := runeCells(r)
		if w+rw > n {
			b.WriteString(strings.Repeat(" ", w+rw-n))
		}
		w += rw
		i += size
	}
	return b.String()
}

// ---- anchoring ----
//
// Terminals disagree about how wide some text is: emoji, flags, CJK, and Indic
// or Thai vowel signs. However carefully the layout measures, some terminal
// draws a stretch of such text a cell or two wider or narrower than planned,
// and everything after it on the row shifts: borders bend, and stale cells
// from the previous frame show through. So the frame is not trusted to the
// terminal's measure at all. Before each uncertain stretch, ECH clears exactly
// the cells the layout gave it; after it, CHA moves the cursor to the column
// where the layout says the stretch ends. Whatever width the terminal uses,
// the next border or word starts in the right column. With line wrap off (see
// cmd/watui) and the last column left empty, a row can't spill onto the next.

// uncertain reports whether terminals may draw r at a width other than
// runeCells(r). ASCII, Latin letters, and the punctuation, arrows, box drawing,
// blocks and braille dots the UI draws itself are one cell everywhere.
func uncertain(r rune) bool {
	switch {
	case r < 0x0300,
		r >= 0x2010 && r <= 0x205e, // general punctuation (– — … · ›)
		r >= 0x2190 && r <= 0x21ff, // arrows
		r >= 0x2500 && r <= 0x259f, // box drawing, block elements
		r >= 0x2800 && r <= 0x28ff: // braille (spinner)
		return false
	}
	return true
}

// anchorFrame anchors every line of a frame; see anchorLine.
func anchorFrame(frame string) string {
	lines := strings.Split(frame, "\n")
	for i, l := range lines {
		lines[i] = anchorLine(l)
	}
	return strings.Join(lines, "\n")
}

// anchorLine wraps each stretch of uncertain text in ECH (clear its cells) and
// CHA (jump to where it ends). A stretch runs on through spaces, ASCII
// punctuation and escape sequences while more uncertain text follows, so a
// sentence in Hindi or a row of emoji is anchored once, not word by word.
// The visible text is unchanged; lines without uncertain text are returned as
// they are.
func anchorLine(line string) string {
	if !strings.ContainsFunc(line, uncertain) {
		return line
	}
	var b strings.Builder
	b.Grow(len(line) + 32)
	col := 0
	for i := 0; i < len(line); {
		if line[i] == 0x1b {
			j := escapeEnd(line, i)
			b.WriteString(line[i:j])
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(line[i:])
		if !uncertain(r) {
			b.WriteString(line[i : i+size])
			col += runeCells(r)
			i += size
			continue
		}
		// Find the end of the stretch: the last uncertain rune before ordinary text.
		end, endW, w := i, 0, 0
		for j := i; j < len(line); {
			if line[j] == 0x1b {
				j = escapeEnd(line, j)
				continue
			}
			r2, s2 := utf8.DecodeRuneInString(line[j:])
			if uncertain(r2) {
				w += runeCells(r2)
				j += s2
				end, endW = j, w
				continue
			}
			if r2 < 0x80 && (r2 == ' ' || isASCIIPunct(r2)) {
				w += runeCells(r2)
				j += s2
				continue
			}
			break
		}
		if endW > 0 {
			b.WriteString("\x1b[" + itoa(endW) + "X") // ECH: clear the stretch's cells
		}
		b.WriteString(line[i:end])
		b.WriteString("\x1b[" + itoa(col+endW+1) + "G") // CHA: columns are 1-based
		col += endW
		i = end
	}
	return b.String()
}

func isASCIIPunct(r rune) bool {
	return (r >= '!' && r <= '/') || (r >= ':' && r <= '@') || (r >= '[' && r <= '`') || (r >= '{' && r <= '~')
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
