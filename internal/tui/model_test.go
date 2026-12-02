package tui

import (
	"strings"
	"testing"

	"github.com/Aacaja/fish-work/internal/config"
	tea "github.com/charmbracelet/bubbletea"
)

func TestBossKeyAndBlurAutoDisguise(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultConfig()
	m := NewAppModel(cfg, dir, true)

	// Open first demo book
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	cmd := m.openBook(m.books[0])
	if cmd != nil {
		msg := cmd()
		_, cmd2 := m.Update(msg)
		if cmd2 != nil {
			m.Update(cmd2())
		}
	}
	if m.view != viewReader {
		t.Fatalf("expected viewReader, got %v", m.view)
	}

	// Single backtick triggers boss mode immediately
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'`'}})
	if !m.bossMode {
		t.Fatalf("expected bossMode=true after pressing backtick")
	}
	bossView := m.View()
	if !strings.Contains(bossView, "Microsoft Windows") {
		t.Fatalf("expected office-diag boss screen, got: %s", bossView[:min(120, len(bossView))])
	}

	// Typing normal keys in boss mode must NOT leak back to reader
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.bossMode {
		t.Fatalf("normal keys/enter should keep bossMode active")
	}

	// Ctrl+R restores reader view
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if m.bossMode {
		t.Fatalf("expected ctrl+r to restore from bossMode")
	}

	// Terminal BlurMsg triggers auto-disguise
	m.Update(tea.BlurMsg{})
	if !m.bossMode {
		t.Fatalf("expected BlurMsg to auto-enable bossMode")
	}

	// Rapid double backtick restores
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'`'}})
	if !m.bossMode {
		t.Fatalf("single backtick in bossMode should stay disguised")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'`'}})
	if m.bossMode {
		t.Fatalf("rapid double backtick should restore from bossMode")
	}
}
