package tui

import (
	"strings"
	"testing"

	"windiag/internal/api"
	"windiag/internal/config"
	tea "github.com/charmbracelet/bubbletea"
)

// newTestModel seeds synthetic in-memory items for unit tests (never compiled into production binary).
func newTestModel(cfg *config.Config) *AppModel {
	m := NewAppModel(cfg)
	m.view = viewShelf
	m.books = []api.Book{
		{BookURL: "mem://item/1", Name: "Sample Item One", Author: "AuthorA", TotalChapterNum: 3},
		{BookURL: "mem://item/2", Name: "Sample Item Two", Author: "AuthorB", TotalChapterNum: 2},
	}
	m.chapters = []api.Chapter{
		{Index: 0, Title: "Segment 1", URL: "mem://item/1/0"},
		{Index: 1, Title: "Segment 2", URL: "mem://item/1/1"},
		{Index: 2, Title: "Segment 3", URL: "mem://item/1/2"},
	}
	return m
}

func loadSyntheticChapter(m *AppModel) {
	m.currentBook = m.books[0]
	m.view = viewReader
	m.chapterIndex = 0
	m.chapterLoading = false
	m.rawChapterText = strings.Repeat("这是一段用于单元测试的中文排版验证文本，确保每行精确折行并且翻页完全不重复。\n\n", 10)
	m.relayoutWithTargetRune(0)
}

func TestBossKeyAndBlurAutoDisguise(t *testing.T) {
	cfg := config.DefaultConfig()
	m := newTestModel(cfg)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	loadSyntheticChapter(m)

	if m.view != viewReader {
		t.Fatalf("expected viewReader, got %v", m.view)
	}

	// Single backtick triggers standby mode immediately
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'`'}})
	if !m.bossMode {
		t.Fatalf("expected bossMode=true after pressing backtick")
	}
	bossView := m.View()
	if !strings.Contains(bossView, "Microsoft Windows") {
		t.Fatalf("expected office-diag standby screen, got: %s", bossView[:min(120, len(bossView))])
	}

	// Typing normal keys in standby mode must NOT leak back to reader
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

	// Terminal BlurMsg triggers auto-standby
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
	cfg := config.DefaultConfig()
	cfg.DocMode = true
	cfg.DocBoxStyle = "quote"
	cfg.DocBoxPos = "bottom"
	cfg.DocBoxLines = 4

	m := newTestModel(cfg)
	m.Update(tea.WindowSizeMsg{Width: 96, Height: 28})
	loadSyntheticChapter(m)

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

	origNovelOff := m.lineOffset
	m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if m.docScroll <= 0 {
		t.Fatalf("expected PgDn to scroll MD doc globally, docScroll=%d", m.docScroll)
	}
	if m.lineOffset != origNovelOff {
		t.Fatalf("expected panel offset unchanged on PgDn, got %d vs %d", m.lineOffset, origNovelOff)
	}

	prevDocScroll := m.docScroll
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if m.lineOffset <= origNovelOff {
		t.Fatalf("expected j to scroll embedded panel, got %d", m.lineOffset)
	}
	if m.docScroll != prevDocScroll {
		t.Fatalf("expected docScroll unchanged when scrolling panel")
	}

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'`'}})
	if !m.bossMode {
		t.Fatalf("expected bossMode=true")
	}
	pureView := m.View()
	if strings.Contains(pureView, "中文排版验证文本") || strings.Contains(pureView, "Note (") {
		t.Fatalf("pure MD standby screen leaked embedded panel content!")
	}
	if !strings.Contains(pureView, "READ-ONLY") {
		t.Fatalf("expected pure MD read-only footer in standby mode")
	}

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if m.docScroll >= prevDocScroll {
		t.Fatalf("expected k in pure-MD standby mode to scroll MD up")
	}

	m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if m.bossMode {
		t.Fatalf("expected ctrl+r to restore from pure-MD standby mode")
	}
}

func TestChineseIMEAndMouseWheel(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.DocMode = true
	cfg.DocBoxPos = "bottom"
	cfg.DocBoxLines = 4
	m := newTestModel(cfg)
	m.Update(tea.WindowSizeMsg{Width: 96, Height: 24})

	m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Type: tea.MouseWheelDown})
	if m.shelfCursor != 1 {
		t.Fatalf("expected shelfCursor=1 after wheel down, got %d", m.shelfCursor)
	}

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'、'}})
	if m.view != viewSearch || !m.searchTyping {
		t.Fatalf("expected Chinese IME 、 to open search, got view=%v typing=%v", m.view, m.searchTyping)
	}

	m.view = viewShelf
	m.searchTyping = false
	loadSyntheticChapter(m)

	m.Update(tea.MouseMsg{Y: 4, Button: tea.MouseButtonWheelDown, Type: tea.MouseWheelDown})
	if m.docScroll <= 0 {
		t.Fatalf("expected wheel at Y=4 to scroll MD doc, got docScroll=%d", m.docScroll)
	}

	boxStart, _ := m.docBoxYRange()
	origOffset := m.lineOffset
	m.Update(tea.MouseMsg{Y: boxStart + 1, Button: tea.MouseButtonWheelDown, Type: tea.MouseWheelDown})
	if m.lineOffset <= origOffset {
		t.Fatalf("expected wheel inside panel (Y=%d) to scroll panel, lineOffset=%d", boxStart+1, m.lineOffset)
	}

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'·'}})
	if !m.bossMode {
		t.Fatalf("expected Chinese IME · to trigger standby mode")
	}
}

func TestTruePageTurnZeroOverlap(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.DocMode = true
	cfg.DocBoxLines = 5
	m := newTestModel(cfg)
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 24})
	loadSyntheticChapter(m)

	total := len(m.wrappedLines)
	if total <= 10 {
		t.Fatalf("expected test chapter to wrap into >10 lines, got %d", total)
	}

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	if m.lineOffset != 5 {
		t.Fatalf("expected exact page turn to offset 5 (zero overlap), got %d", m.lineOffset)
	}

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	if m.lineOffset != 10 {
		t.Fatalf("expected exact page turn to offset 10, got %d", m.lineOffset)
	}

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
