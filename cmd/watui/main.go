// Command watui is a terminal UI for WhatsApp that talks to the WhatsApp bridge
// (see whatsapp-bridge/) over its REST API.
//go:build ignore
// +build ignore

package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sanjeevik89/watui/internal/config"
	"github.com/sanjeevik89/watui/internal/ui"
)

func main() {
	cfg := config.DefaultConfig()
	if err := cfg.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "watui: could not create %s: %v\n", cfg.CachePath, err)
		os.Exit(1)
	}

	model, err := ui.NewModelWithConfig(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "watui: %v\n", err)
		os.Exit(1)
	}

	restore := noLineWrap()
	_, err = tea.NewProgram(model, tea.WithAltScreen()).Run()
	restore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "watui: %v\n", err)
		os.Exit(1)
	}
}

// noLineWrap turns the terminal's automatic line wrap (DECAWM) off while WaTUI
// runs and returns the function that turns it back on. A line the terminal
// draws wider than WaTUI planned then can't spill onto the next row and shift
// the whole screen; it is cut at the edge instead.
func noLineWrap() (restore func()) {
	if fi, err := os.Stdout.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return func() {}
	}
	fmt.Fprint(os.Stdout, "\x1b[?7l")
	return func() { fmt.Fprint(os.Stdout, "\x1b[?7h") }
}
