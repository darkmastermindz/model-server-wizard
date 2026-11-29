package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestConfigurationInputAcceptsTyping(t *testing.T) {
	model := NewModel()
	model.step = 1
	original := model.inputs[0].Value()
	updatedModel, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	updated := updatedModel.(Model)
	if got := updated.inputs[0].Value(); got != original+"x" {
		t.Fatalf("typed text was not applied: %q", got)
	}
}

func TestServerRoleUsesServerStepsAndOnlyStorageInput(t *testing.T) {
	model := NewModel("server")
	if model.config.Role != "server" {
		t.Fatalf("role = %q, want server", model.config.Role)
	}
	if got := model.stepOrder(); len(got) != 5 || got[1] != 1 || got[2] != 5 {
		t.Fatalf("unexpected server steps: %v", got)
	}
	if got := model.activeInputIndices(); len(got) != 1 || got[0] != 4 {
		t.Fatalf("unexpected server inputs: %v", got)
	}
	welcomeModel, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if got := welcomeModel.(Model).step; got != 1 {
		t.Fatalf("welcome blocked server configuration access: step %d", got)
	}
	model.step = 1
	model.inputs[4].SetValue("/srv/models")
	updatedModel, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated := updatedModel.(Model)
	if updated.step != 5 {
		t.Fatalf("server did not advance to directory setup: step %d", updated.step)
	}
}

func TestNonMacHostUsesClientRoleAndAccuratePlatformText(t *testing.T) {
	if got := hostPlatformFor("linux", "arm64"); got != "Linux arm64" {
		t.Fatalf("Linux platform label = %q", got)
	}
	if got := hostPlatformFor("windows", "amd64"); got != "Windows amd64" {
		t.Fatalf("Windows platform label = %q", got)
	}
	if help := welcomeHelp("linux"); !strings.Contains(help, "switch role") {
		t.Fatalf("Linux help does not advertise server mode switch: %q", help)
	}
}

func TestMouseSidebarNavigatesOneStepAtATime(t *testing.T) {
	model := NewModel("client")
	updated, _ := model.Update(tea.MouseMsg{
		X: 5, Y: 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress,
	})
	next := updated.(Model)
	if next.step != 1 {
		t.Fatalf("mouse did not advance from welcome to configuration: step %d", next.step)
	}

	updated, _ = next.Update(tea.MouseMsg{
		X: 5, Y: 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress,
	})
	if got := updated.(Model).step; got != 0 {
		t.Fatalf("mouse did not return to welcome: step %d", got)
	}
}

func TestEscapeReturnsFromConfiguration(t *testing.T) {
	model := NewModel("client")
	model.step = 1
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if got := updated.(Model).step; got != 0 {
		t.Fatalf("escape did not return from configuration: step %d", got)
	}
}
