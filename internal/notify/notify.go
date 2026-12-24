// Package notify plays a sound and shows a desktop notification for incoming
// messages. Both are best-effort: failures are silent so the TUI never breaks.
//
// Environment variables:
//
//	WATUI_NO_SOUND=1           disable the notification sound
//	WATUI_NO_DESKTOP_NOTIFY=1  disable desktop notifications
//	WATUI_SOUND=/path/to/file  play this audio file instead of the default tone
package notify

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// start launches a command without waiting for it, reaping it in the background.
var start = func(name string, args ...string) bool {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return false
	}
	go cmd.Wait() //nolint:errcheck // best effort
	return true
}

var fileExists = func(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Clean collapses whitespace and truncates to maxLen runes (with "...").
func Clean(s string, maxLen int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return string(r[:maxLen])
	}
	return string(r[:maxLen-3]) + "..."
}

func escapeAppleScript(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

func escapePowerShell(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

// desktopCommand builds the platform-specific notification command, or "" if unsupported.
func desktopCommand(goos, title, subtitle, body string) (string, []string) {
	title = Clean(title, 80)
	subtitle = Clean(subtitle, 120)
	body = Clean(body, 240)

	switch goos {
	case "darwin":
		script := `display notification "` + escapeAppleScript(body) + `" with title "` + escapeAppleScript(title) + `"`
		if subtitle != "" {
			script += ` subtitle "` + escapeAppleScript(subtitle) + `"`
		}
		return "osascript", []string{"-e", script}
	case "linux":
		text := body
		if subtitle != "" {
			text = subtitle + "\n" + body
		}
		return "notify-send", []string{"--app-name=watui", title, text}
	case "windows":
		text := body
		if subtitle != "" {
			text = subtitle + " - " + body
		}
		ps := strings.Join([]string{
			"Add-Type -AssemblyName System.Windows.Forms",
			"Add-Type -AssemblyName System.Drawing",
			"$n = New-Object System.Windows.Forms.NotifyIcon",
			"$n.Icon = [System.Drawing.SystemIcons]::Information",
			"$n.BalloonTipTitle = '" + escapePowerShell(title) + "'",
			"$n.BalloonTipText = '" + escapePowerShell(text) + "'",
			"$n.Visible = $true",
			"$n.ShowBalloonTip(5000)",
			"Start-Sleep -Seconds 6",
			"$n.Dispose()",
		}, "; ")
		return "powershell.exe", []string{"-NoProfile", "-NonInteractive", "-Command", ps}
	}
	return "", nil
}

// Desktop shows a desktop notification. It returns false if disabled or unsupported.
func Desktop(title, subtitle, body string) bool {
	if os.Getenv("WATUI_NO_DESKTOP_NOTIFY") == "1" || strings.TrimSpace(body) == "" {
		return false
	}
	if title == "" {
		title = "WaTUI"
	}
	name, args := desktopCommand(runtime.GOOS, title, subtitle, body)
	if name == "" {
		return false
	}
	return start(name, args...)
}

// soundCandidates lists the commands to try, in order, for the incoming-message sound.
func soundCandidates(goos, custom string) [][]string {
	var c [][]string
	switch goos {
	case "darwin":
		if custom != "" && fileExists(custom) {
			c = append(c, []string{"afplay", custom})
		}
		if ping := "/System/Library/Sounds/Ping.aiff"; fileExists(ping) {
			c = append(c, []string{"afplay", ping})
		}
	case "linux":
		if custom != "" && fileExists(custom) {
			c = append(c, []string{"paplay", custom}, []string{"aplay", "-q", custom})
		}
		for _, f := range []string{
			"/usr/share/sounds/freedesktop/stereo/complete.oga",
			"/usr/share/sounds/freedesktop/stereo/message.oga",
		} {
			if fileExists(f) {
				c = append(c, []string{"paplay", f})
			}
		}
		if wav := "/usr/share/sounds/sound-icons/echocancel.wav"; fileExists(wav) {
			c = append(c, []string{"aplay", "-q", wav})
		}
	case "windows":
		c = append(c, []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
			"[console]::Beep(1050, 45); [console]::Beep(1400, 65)"})
	}
	return c
}

// Sound plays a short incoming-message sound, falling back to the terminal bell.
func Sound() {
	if os.Getenv("WATUI_NO_SOUND") == "1" {
		return
	}
	for _, cand := range soundCandidates(runtime.GOOS, strings.TrimSpace(os.Getenv("WATUI_SOUND"))) {
		if start(cand[0], cand[1:]...) {
			return
		}
	}
	os.Stdout.WriteString("\a")
}

// OpenFile opens a file with the operating system's default application.
func OpenFile(path string) bool {
	switch runtime.GOOS {
	case "darwin":
		return start("open", path)
	case "windows":
		return start("cmd", "/c", "start", "", path)
	default:
		return start("xdg-open", path)
	}
}
