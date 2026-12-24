package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// The footer's clock: local time at the bottom right, like a desktop menu bar.

const (
	clockTime = "15:04"           // always shown when a key hint fits beside it
	clockDate = "Mon 2 Jan 15:04" // shown when the key hints leave room
	clockGap  = 2                 // cells between the key hints and the clock
)

// clockMsg wakes the model at the start of a minute so the clock moves on.
type clockMsg time.Time

// clockCmd waits for the start of the next minute after now.
func clockCmd(now time.Time) tea.Cmd {
	return tea.Tick(untilNextMinute(now), func(t time.Time) tea.Msg { return clockMsg(t) })
}

// untilNextMinute is how long from now until the clock shows the next minute.
func untilNextMinute(now time.Time) time.Duration {
	return now.Truncate(time.Minute).Add(time.Minute).Sub(now)
}

// timeNow is the wall clock. Tests replace it through nowFn.
func (m Model) timeNow() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

// clockHintCells is how many cells the clock takes from the key hints when it
// shows only the time, or 0 when it isn't shown: it needs room for itself and at
// least the first hint (whose width, separator included, is firstHint) in avail.
func clockHintCells(now time.Time, avail, firstHint int) int {
	if now.IsZero() || firstHint == 0 {
		return 0
	}
	need := clockGap + len(clockTime)
	if firstHint+need > avail {
		return 0
	}
	return need
}

// clockText is the clock for spare cells left after the key hints: the date
// and time when it fits, otherwise the time.
func clockText(now time.Time, spare int) string {
	if full := now.Format(clockDate); clockGap+cellWidth(full) <= spare {
		return full
	}
	return now.Format(clockTime)
}
