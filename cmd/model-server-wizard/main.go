package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/darkmastermindz/model-server-wizard/internal/ui"
)

func main() {
	program := tea.NewProgram(ui.NewModel(), tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "model-server-wizard:", err)
		os.Exit(1)
	}
}
