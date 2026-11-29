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
