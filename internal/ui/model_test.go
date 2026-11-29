package ui

import (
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
