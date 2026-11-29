package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/darkmastermindz/model-server-wizard/internal/ui"
)

func main() {
	role := flag.String("role", "", "startup role: client or server (default: saved role, then client)")
	flag.Parse()
	if *role != "" && *role != "client" && *role != "server" {
		fmt.Fprintln(os.Stderr, "model-server-wizard: -role must be client or server")
		os.Exit(2)
	}
	program := tea.NewProgram(ui.NewModel(*role), tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "model-server-wizard:", err)
		os.Exit(1)
	}
}
