package scaffold

import (
	"slices"
	"testing"
)

func TestAgentPointerFiles(t *testing.T) {
	want := []string{".cursor/rules/gonext.mdc", ".github/copilot-instructions.md", "CLAUDE.md", "GEMINI.md"}
	got := AgentPointerFiles()
	if !slices.Equal(got, want) {
		t.Fatalf("AgentPointerFiles() = %v, want %v", got, want)
	}
	got[0] = "mutated"
	if AgentPointerFiles()[0] != want[0] {
		t.Error("AgentPointerFiles() returned a slice aliasing package state")
	}
}
