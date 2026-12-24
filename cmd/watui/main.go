// Command watui is a terminal UI for WhatsApp that talks to the WhatsApp bridge
// (see whatsapp-bridge/) over its REST API.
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

	if _, err := tea.NewProgram(model, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "watui: %v\n", err)
		os.Exit(1)
	}
}
