package ui

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sanjeevik89/watui/pkg/types"
)

// trickyTexts is text real chats are full of that terminals measure
// differently: emoji sequences, scripts with spacing marks, wide characters,
// and control or bidi characters that must never reach the terminal.
var trickyTexts = []string{
	"Great job 👍🏽👍🏾 🙏🏻",
	"Love you ❤️❤️ ☺️",
	"Family 👨‍👩‍👧‍👦 trip 👩🏽‍💻",
	"Go 🇮🇳 🇺🇸 🇬🇧!",
	"Call 1️⃣ or #️⃣ now",
	"नमस्ते, कैसे हो? कल मिलते हैं",
	"வணக்கம் நண்பா, எப்படி இருக்கீங்க",
	"สวัสดีครับ ไปกินข้าวกัน",
	"你好，世界！明天见",
	"tab\there\r\nnew line\nthird",
	"esc \x1b[31mred\x1b[0m bell\a nul\x00 del\x7f c1\u0085",
	"rtl \u202eevil\u202c mark \u200f isolate \u2066x\u2069",
	"🏳️‍🌈 pride ✌🏻 🧑‍🤝‍🧑 ok",
	"plain ascii message that is fairly long so it wraps across the pane width nicely",
}

// trickyModel is an offline model whose chats and messages are all tricky text.
func trickyModel(t *testing.T, w, h int) Model {
	m := readyModel(t, w, h)
	now := time.Now()
	n := len(trickyTexts)
	var chats []types.Contact
	for i, name := range trickyTexts {
		jid := fmt.Sprintf("1555010%04d@s.whatsapp.net", i)
		if i%4 == 1 {
			jid = fmt.Sprintf("1203630000%04d@g.us", i)
		}
		chats = append(chats, types.Contact{JID: jid, Name: name, IsGroup: strings.HasSuffix(jid, "@g.us"),
			LastMsg: trickyTexts[(i+1)%n], LastMessageTime: now.Add(-time.Duration(i) * time.Minute),
			Unread: i % 3, Phone: "+1555010" + fmt.Sprintf("%04d", i)})
		var msgs []types.Message
		for j, body := range trickyTexts {
			msg := types.Message{ID: fmt.Sprintf("%d-%d", i, j), From: fmt.Sprintf("1555020%04d", j), Text: body,
				Timestamp: now.Add(time.Duration(j-n) * time.Minute), IsOwn: j%3 == 0, Delivered: true,
				SenderName: trickyTexts[(j+2)%n]}
			if j%5 == 4 {
				msg.QuotedText = trickyTexts[(j+3)%n]
			}
			if j%7 == 6 {
				msg.MediaType, msg.Filename = "document", trickyTexts[(j+4)%n]+".pdf"
			}
			msgs = append(msgs, msg)
		}
		m.messages[jid] = msgs
	}
	m.setContacts(chats)
	return m
}

// checkFrame fails when a frame would not fit a terminal that measures each
// code point on its own (ChromeOS Terminal, xterm.js), the way the layout
// code measures grapheme clusters, or when control characters leak through.
func checkFrame(t *testing.T, view string, w, h int, step string) {
	t.Helper()
	lines := strings.Split(view, "\n")
	assert.Equal(t, h, len(lines), "%s: frame height", step)
	for i, line := range lines {
		assert.LessOrEqual(t, ansi.StringWidthWc(line), w, "%s: line %d too wide per code point: %q", step, i, ansi.Strip(line))
		assert.LessOrEqual(t, ansi.StringWidth(line), w, "%s: line %d too wide per grapheme: %q", step, i, ansi.Strip(line))
		for _, r := range ansi.Strip(line) {
			if r < 0x20 || (r >= 0x7f && r <= 0x9f) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
				t.Errorf("%s: line %d has control character %U: %q", step, i, r, ansi.Strip(line))
				break
			}
		}
	}
}

// Moving through chats full of emoji and complex scripts keeps every frame
// inside the terminal, so nothing wraps and the screen never gets garbled.
func TestTrickyTextNeverOverflowsTheTerminal(t *testing.T) {
	steps := []string{"j", "j", "down", "down", "j", "down", "k", "up", "k", "j", "down", "down", "down", "j",
		"tab", "up", "up", "esc", "esc", "space", "b", "g", "G", "/", "e", "esc", "?", "esc", "t", "esc", "n", "p"}
	for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 34}, {160, 48}} {
		w, h := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", w, h), func(t *testing.T) {
			var clamped []string
			onClamp = func(line string) { clamped = append(clamped, ansi.Strip(line)) }
			t.Cleanup(func() { onClamp = nil })
			defer func() { assert.Empty(t, clamped, "the layout itself must fit; clampFrame is only a guard") }()
			m := trickyModel(t, w, h)
			checkFrame(t, m.View(), w, h, "start")
			for i, k := range steps {
				m = press(m, k)
				checkFrame(t, m.View(), w, h, fmt.Sprintf("step %d (%s)", i, k))
				if t.Failed() {
					return
				}
			}
			require.NotEmpty(t, m.activeChat)
		})
	}
}

func TestCleanTextKeepsEmojiButDropsWhatTerminalsDisagreeOn(t *testing.T) {
	assert.Equal(t, "Great job 👍👍 🙏", SanitizeLine("Great job 👍🏽👍🏾 🙏🏻"), "skin tones go, emoji stay")
	assert.Equal(t, "Love ❤ ☺", SanitizeLine("Love ❤️ ☺️"), "variation selectors go")
	assert.Equal(t, "Call 1 or #", SanitizeLine("Call 1️⃣ or #️⃣"), "keycap marks go")
	assert.Equal(t, "👨👩👧", SanitizeLine("👨‍👩‍👧"), "joiners go, the people stay")
	assert.Equal(t, "esc red bell nul del c1", SanitizeLine("esc \x1b[31mred\x1b[0m bell\a nul\x00 del\x7f c1\u0085"))
	assert.Equal(t, "rtl evil mark", SanitizeLine("rtl \u202eevil\u202c mark\u200f"))
	assert.Equal(t, "a b  c", SanitizeLine("a\tb\r\nc"))
	assert.Equal(t, "a\nb", cleanText("a\r\nb", true), "message bodies keep their line breaks")
	assert.Equal(t, "नमस्ते 你好 🇮🇳", SanitizeLine("नमस्ते 你好 🇮🇳"), "scripts, wide characters and flags are untouched")
}

func TestCutCellsCountsEveryCodePoint(t *testing.T) {
	assert.Equal(t, "abc", cutCells("abc", 3, "…"))
	assert.Equal(t, "ab…", cutCells("abcd", 3, "…"))
	tamil := "வணக்கம் நண்பா"
	require.Equal(t, 10, cellWidth(tamil), "vowel signs take a cell each")
	for n := 0; n <= 10; n++ {
		assert.LessOrEqual(t, cellWidth(cutCells(tamil, n, "")), n)
	}
	assert.Equal(t, "a", cutCells("a😀b", 2, ""), "a wide rune that doesn't fit is left out")
	assert.Equal(t, 8, cellWidth("🇮🇳🇺🇸"), "flags count four cells: two per regional indicator")
	assert.Equal(t, 10, cellWidth("\x1b[1mtext\x1b[0m 😀 ok"), "escape sequences take no room")
	styled := "\x1b[1mbold text\x1b[0m"
	cut := cutCells(styled, 4, "")
	assert.Equal(t, "bold", ansi.Strip(cut))
	assert.True(t, strings.HasSuffix(cut, "\x1b[0m"), "the reset after the cut is kept")

	assert.Equal(t, "cd", cutCellsLeft("abcd", 2))
	assert.Equal(t, " b", cutCellsLeft("😀b", 1), "a split wide rune becomes a space")
	assert.Equal(t, "\x1b[1mxt\x1b[0m", cutCellsLeft("\x1b[1mtext\x1b[0m", 2), "styles before the cut are kept")
}

func TestClampFrameCutsAndReports(t *testing.T) {
	var seen []string
	onClamp = func(line string) { seen = append(seen, line) }
	defer func() { onClamp = nil }()
	out := clampFrame("fits\n"+strings.Repeat("x", 12)+"\nalso fits\nextra", 10, 3)
	assert.Equal(t, "fits\n"+strings.Repeat("x", 10)+"\nalso fits", out)
	assert.Len(t, seen, 1)
}

// simDraw draws one frame line the way a terminal with its own idea of
// character widths does, with line wrap off: CHA moves the cursor, ECH clears
// cells, text that reaches the edge overwrites the last cells.
func simDraw(line string, width int, cells func(rune) int) []rune {
	row := []rune(strings.Repeat(" ", width))
	x := 0
	for i := 0; i < len(line); {
		if line[i] == 0x1b {
			j := escapeEnd(line, i)
			seq := line[i:j]
			if len(seq) > 2 && seq[1] == '[' {
				n, err := strconv.Atoi(seq[2 : len(seq)-1])
				if err != nil {
					n = 1
				}
				switch seq[len(seq)-1] {
				case 'G':
					x = min(max(0, n-1), width-1)
				case 'X':
					for k := 0; k < max(1, n) && x+k < width; k++ {
						row[x+k] = ' '
					}
				}
			}
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(line[i:])
		i += size
		w := cells(r)
		if w == 0 {
			continue
		}
		if x+w > width {
			x = max(0, width-w)
		}
		row[x] = r
		for k := 1; k < w && x+k < width; k++ {
			row[x+k] = 0 // right half of a wide character
		}
		x = min(x+w, width-1)
	}
	return row
}

func isBorder(r rune) bool { return r >= 0x2500 && r <= 0x257f }

// Terminals that size text differently than the layout still get every pane
// border in its column, because uncertain text is anchored.
func TestBordersStayPutWhateverWidthsTheTerminalUses(t *testing.T) {
	models := map[string]func(rune) int{
		"pyte (vowel signs take no cell)": func(r rune) int {
			if unicode.Is(unicode.Mc, r) {
				return 0
			}
			return runeCells(r)
		},
		"narrow (emoji and flags one cell)": func(r rune) int {
			if unicode.Is(unicode.Mc, r) {
				return 0
			}
			if r >= 0x1f000 && runeCells(r) == 2 || r >= 0x1f1e6 && r <= 0x1f1ff {
				return 1
			}
			return runeCells(r)
		},
		"wide (emoji fonts draw ❤ ✌ ☺ two cells)": func(r rune) int {
			if r >= 0x2600 && r <= 0x27bf {
				return 2
			}
			return runeCells(r)
		},
	}
	steps := []string{"j", "down", "j", "down", "k", "tab", "up", "esc", "esc", "j", "j", "down"}
	for _, size := range [][2]int{{80, 24}, {120, 34}} {
		w, h := size[0], size[1]
		m := trickyModel(t, w, h)
		for s, k := range append([]string{""}, steps...) {
			if k != "" {
				m = press(m, k)
			}
			for li, line := range strings.Split(m.View(), "\n") {
				want := simDraw(line, w, runeCells)
				for name, cells := range models {
					got := simDraw(line, w, cells)
					for x, r := range want {
						if isBorder(r) && got[x] != r {
							t.Fatalf("%dx%d step %d (%s), %s: line %d column %d should be %q, got %q\n want %q\n  got %q",
								w, h, s, k, name, li, x, r, got[x], string(want), string(got))
						}
					}
				}
			}
		}
	}
}

// Without anchoring the same frames do bend in those terminals, so the test
// above is really testing something.
func TestUnanchoredFramesWouldBend(t *testing.T) {
	m := press(trickyModel(t, 80, 24), "j", "down")
	narrow := func(r rune) int {
		if r >= 0x1f000 && runeCells(r) == 2 || r >= 0x1f1e6 && r <= 0x1f1ff {
			return 1
		}
		return runeCells(r)
	}
	bent := 0
	for _, line := range strings.Split(m.View(), "\n") {
		plain := ansi.Strip(line) // drops the anchors
		want, got := simDraw(plain, 80, runeCells), simDraw(plain, 80, narrow)
		for x, r := range want {
			if isBorder(r) && got[x] != r {
				bent++
				break
			}
		}
	}
	assert.Greater(t, bent, 0)
}

func TestAnchorLineKeepsTextAndSkipsPlainLines(t *testing.T) {
	plain := "│ hello · world ─ ok │"
	assert.Equal(t, plain, anchorLine(plain), "nothing uncertain, nothing added")
	line := "ab 👍 नमस्ते, hi"
	out := anchorLine(line)
	assert.Equal(t, line, ansi.Strip(out), "visible text is unchanged")
	assert.Equal(t, "ab \x1b[7X👍 नमस्ते\x1b[11G, hi", out, "one stretch: cleared, drawn, then the cursor set after it")
}
