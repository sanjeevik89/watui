package notify

import (
	"strings"
	"testing"
)

// stubStart records commands instead of running them.
func stubStart(t *testing.T) *[][]string {
	t.Helper()
	var calls [][]string
	orig := start
	start = func(name string, args ...string) bool {
		calls = append(calls, append([]string{name}, args...))
		return true
	}
	t.Cleanup(func() { start = orig })
	return &calls
}

func TestClean(t *testing.T) {
	if got := Clean("  a \n b\tc ", 80); got != "a b c" {
		t.Fatalf("Clean collapse = %q", got)
	}
	if got := Clean("abcdefghij", 6); got != "abc..." {
		t.Fatalf("Clean truncate = %q", got)
	}
	if got := Clean("héllo wörld", 8); got != "héllo..." {
		t.Fatalf("Clean must count runes, got %q", got)
	}
}

func TestDesktopCommandPerPlatform(t *testing.T) {
	name, args := desktopCommand("darwin", `Ann "A"`, "Team", `say \hi`)
	if name != "osascript" || !strings.Contains(args[1], `with title "Ann \"A\""`) ||
		!strings.Contains(args[1], `display notification "say \\hi"`) || !strings.Contains(args[1], `subtitle "Team"`) {
		t.Fatalf("darwin: %s %q", name, args)
	}

	name, args = desktopCommand("linux", "Ann", "", "hi")
	if name != "notify-send" || args[len(args)-1] != "hi" || args[len(args)-2] != "Ann" {
		t.Fatalf("linux: %s %q", name, args)
	}

	name, args = desktopCommand("windows", "O'Neil", "", "it's here")
	if name != "powershell.exe" || !strings.Contains(args[len(args)-1], "'O''Neil'") {
		t.Fatalf("windows: %s %q", name, args)
	}

	if name, _ := desktopCommand("plan9", "a", "", "b"); name != "" {
		t.Fatalf("unsupported OS should give no command, got %s", name)
	}
}

func TestDesktopRespectsOptOutAndEmptyBody(t *testing.T) {
	calls := stubStart(t)

	t.Setenv("WATUI_NO_DESKTOP_NOTIFY", "1")
	if Desktop("Ann", "", "hi") {
		t.Fatal("WATUI_NO_DESKTOP_NOTIFY=1 should disable notifications")
	}
	t.Setenv("WATUI_NO_DESKTOP_NOTIFY", "")
	if Desktop("Ann", "", "   ") {
		t.Fatal("empty body should not notify")
	}
	if len(*calls) != 0 {
		t.Fatalf("no command should run, got %v", *calls)
	}
}

func TestSoundRespectsOptOutAndPrefersCustomFile(t *testing.T) {
	calls := stubStart(t)
	t.Setenv("WATUI_NO_SOUND", "1")
	Sound()
	if len(*calls) != 0 {
		t.Fatalf("WATUI_NO_SOUND=1 should be silent, got %v", *calls)
	}

	origExists := fileExists
	t.Cleanup(func() { fileExists = origExists })
	fileExists = func(p string) bool { return true }

	c := soundCandidates("darwin", "/tmp/ding.aiff")
	if len(c) < 2 || c[0][1] != "/tmp/ding.aiff" {
		t.Fatalf("custom sound should be tried first: %v", c)
	}
	c = soundCandidates("linux", "")
	if len(c) == 0 || c[0][0] != "paplay" {
		t.Fatalf("linux should try paplay: %v", c)
	}
	if c := soundCandidates("windows", ""); len(c) != 1 || c[0][0] != "powershell.exe" {
		t.Fatalf("windows should beep via powershell: %v", c)
	}
}
