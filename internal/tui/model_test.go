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

func TestDocEmbedDualScrollAndPureMDBoss(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.DocMode = true
	cfg.DocBoxStyle = "quote"
	cfg.DocBoxPos = "bottom"
	cfg.DocBoxLines = 4

	m := NewAppModel(cfg, dir, true)
	m.Update(tea.WindowSizeMsg{Width: 96, Height: 28})
	cmd := m.openBook(m.books[0])
	if cmd != nil {
		msg := cmd()
		_, cmd2 := m.Update(msg)
		if cmd2 != nil {
			m.Update(cmd2())
		}
	}

	// Render all 3 styles & 3 positions
	for _, st := range allDocBoxStyles {
		for _, pos := range allDocBoxPos {
			m.cfg.DocBoxStyle = st
			m.cfg.DocBoxPos = pos
			v := m.View()
			if !strings.Contains(v, "DOC [RENDERED] //") {
				t.Fatalf("expected compiled MD doc header in style=%s pos=%s", st, pos)
			}
		}
	}
	// Toggle V -> SOURCE -> RENDERED
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'V'}})
	if !strings.Contains(m.View(), "DOC [SOURCE] //") {
		t.Fatalf("expected V to toggle to SOURCE view")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'V'}})
	if !strings.Contains(m.View(), "DOC [RENDERED] //") {
		t.Fatalf("expected V to toggle back to RENDERED view")
	}
	m.cfg.DocBoxStyle = "quote"
	m.cfg.DocBoxPos = "bottom"

	// PgDn globally scrolls MD document without moving novel box offset
	origNovelOff := m.lineOffset
	m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if m.docScroll <= 0 {
		t.Fatalf("expected PgDn to scroll MD doc globally, docScroll=%d", m.docScroll)
	}
	if m.lineOffset != origNovelOff {
		t.Fatalf("expected novel offset unchanged on PgDn, got %d vs %d", m.lineOffset, origNovelOff)
	}

	// j scrolls embedded novel box independently without changing docScroll
	prevDocScroll := m.docScroll
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if m.lineOffset <= origNovelOff {
		t.Fatalf("expected j to scroll embedded novel box, got %d", m.lineOffset)
	}
	if m.docScroll != prevDocScroll {
		t.Fatalf("expected docScroll unchanged when scrolling box")
	}

	// Boss key in DocMode hides embedded novel box completely leaving ONLY pure MD doc!
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'`'}})
	if !m.bossMode {
		t.Fatalf("expected bossMode=true")
	}
	pureView := m.View()
	if strings.Contains(pureView, "演示章节") || strings.Contains(pureView, "Note (") {
		t.Fatalf("pure MD boss screen leaked embedded novel content!")
	}
	if !strings.Contains(pureView, "READ-ONLY") {
		t.Fatalf("expected pure MD read-only footer in boss mode")
	}

	// Even in pure-MD boss mode, user can keep scrolling the real MD document!
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if m.docScroll >= prevDocScroll {
		t.Fatalf("expected k in pure-MD boss mode to scroll MD up")
	}

	// Ctrl+R restores embedded novel box
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if m.bossMode {
		t.Fatalf("expected ctrl+r to restore from pure-MD boss mode")
	}
}

func TestChineseIMEAndMouseWheel(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.DocMode = true
	cfg.DocBoxPos = "bottom"
	cfg.DocBoxLines = 4
	m := NewAppModel(cfg, dir, true)
	m.Update(tea.WindowSizeMsg{Width: 96, Height: 24})

	// Mouse wheel down on bookshelf moves shelfCursor
	m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Type: tea.MouseWheelDown})
	if m.shelfCursor != 1 {
		t.Fatalf("expected shelfCursor=1 after wheel down, got %d", m.shelfCursor)
	}

	// Chinese IME 、 triggers global search on shelf
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'、'}})
	if m.view != viewSearch || !m.searchTyping {
		t.Fatalf("expected Chinese IME 、 to open search, got view=%v typing=%v", m.view, m.searchTyping)
	}

	// Back to shelf and open book in DocMode
	m.view = viewShelf
	m.searchTyping = false
	cmd := m.openBook(m.books[0])
	if cmd != nil {
		msg := cmd()
		_, cmd2 := m.Update(msg)
		if cmd2 != nil {
			m.Update(cmd2())
		}
	}

	// Mouse wheel over top MD region scrolls MD document
	m.Update(tea.MouseMsg{Y: 4, Button: tea.MouseButtonWheelDown, Type: tea.MouseWheelDown})
	if m.docScroll <= 0 {
		t.Fatalf("expected wheel at Y=4 to scroll MD doc, got docScroll=%d", m.docScroll)
	}

	// Mouse wheel inside bottom embedded novel box scrolls novel box
	boxStart, _ := m.docBoxYRange()
	origOffset := m.lineOffset
	m.Update(tea.MouseMsg{Y: boxStart + 1, Button: tea.MouseButtonWheelDown, Type: tea.MouseWheelDown})
	if m.lineOffset <= origOffset {
		t.Fatalf("expected wheel inside novel box (Y=%d) to scroll novel, lineOffset=%d", boxStart+1, m.lineOffset)
	}

	// Chinese IME · triggers boss mode
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'·'}})
	if !m.bossMode {
		t.Fatalf("expected Chinese IME · to trigger boss mode")
	}
}

func TestTruePageTurnZeroOverlap(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.DocMode = true
	cfg.DocBoxLines = 5
	m := NewAppModel(cfg, dir, true)
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 24})

	cmd := m.openBook(m.books[0])
	if cmd != nil {
		msg := cmd()
		_, cmd2 := m.Update(msg)
		if cmd2 != nil {
			m.Update(cmd2())
		}
	}

	total := len(m.wrappedLines)
	if total <= 10 {
		t.Fatalf("expected demo chapter to wrap into >10 lines, got %d", total)
	}

	// Page 1: offset 0 -> Space -> Page 2: exact offset 5 (zero overlap!)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	if m.lineOffset != 5 {
		t.Fatalf("expected exact page turn to offset 5 (zero overlap), got %d", m.lineOffset)
	}

	// Space again -> exact offset 10
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	if m.lineOffset != 10 {
		t.Fatalf("expected exact page turn to offset 10, got %d", m.lineOffset)
	}

	// Keep pressing Space until the last partial page; ensure it never snaps backwards to repeat lines
	prev := m.lineOffset
	for m.chapterIndex == 0 {
		_, nextCmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
		if m.chapterIndex == 0 {
			if m.lineOffset != prev+5 {
				t.Fatalf("expected monotonic +5 page turn without snapping back, prev=%d got=%d total=%d", prev, m.lineOffset, total)
			}
			prev = m.lineOffset
		}
		_ = nextCmd
	}
	if m.chapterIndex != 1 {
		t.Fatalf("expected advancing to chapter 1 after last page, got %d", m.chapterIndex)
	}
}



