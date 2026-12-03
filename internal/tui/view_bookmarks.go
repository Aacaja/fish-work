package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Aacaja/fish-work/internal/api"
	"github.com/Aacaja/fish-work/internal/disguise"
	"github.com/Aacaja/fish-work/internal/reader"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m *AppModel) cmdLoadBookmarks() tea.Cmd {
	if m.demoMode {
		return func() tea.Msg {
			return bookmarksLoadedMsg{items: []api.Bookmark{
				{
					BookName:     "凡人修仙传（演示）",
					ChapterIndex: 0,
					ChapterName:  "第一章 山边小村",
					BookText:     "微风拂过青石小路，远处的群山笼罩在薄薄的晨雾之中。",
				},
			}}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		items, err := m.client.GetBookmarks(ctx)
		return bookmarksLoadedMsg{items: items, err: err}
	}
}

func (m *AppModel) updateBookmarks(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "j", "down":
		if len(m.bookmarks) > 0 && m.bookmarkCursor < len(m.bookmarks)-1 {
			m.bookmarkCursor++
		}
	case "k", "up":
		if m.bookmarkCursor > 0 {
			m.bookmarkCursor--
		}
	case "r":
		m.bookmarksLoading = true
		return m, m.cmdLoadBookmarks()
	case "d":
		if len(m.bookmarks) > 0 && m.bookmarkCursor < len(m.bookmarks) && !m.demoMode {
			target := m.bookmarks[m.bookmarkCursor]
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				err := m.client.DeleteBookmarks(ctx, []api.Bookmark{target})
				if err != nil {
					return bookActionMsg{err: err}
				}
				items, err := m.client.GetBookmarks(ctx)
				return bookmarksLoadedMsg{items: items, err: err}
			}
		}
	case "enter":
		if len(m.bookmarks) > 0 && m.bookmarkCursor < len(m.bookmarks) {
			bm := m.bookmarks[m.bookmarkCursor]
			// If same book is open, jump directly
			if m.currentBook.Name == bm.BookName && m.currentBook.BookURL != "" {
				m.view = viewReader
				return m, m.gotoChapter(int(bm.ChapterIndex), int(bm.ChapterPos))
			}
			// Otherwise find matching book on shelf
			for _, b := range m.books {
				if b.Name == bm.BookName {
					m.currentBook = b
					m.chapterIndex = int(bm.ChapterIndex)
					m.pendingCharPos = int(bm.ChapterPos)
					m.chapterLoading = true
					m.view = viewReader
					return m, m.cmdLoadCatalog(b, false)
				}
			}
			m.setStatus("book not on shelf", true)
		}
	case "q", "esc":
		m.view = m.prevView
	}
	return m, nil
}

func (m *AppModel) viewBookmarks() string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	norm := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	sel := lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Background(lipgloss.Color("236"))
	if m.cfg.LowColorMode {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		norm = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		sel = lipgloss.NewStyle().Reverse(true)
	}

	var out []string
	out = append(out, dim.Render(reader.TruncateWidth(fmt.Sprintf("SAVED CHECKPOINTS // %d entries", len(m.bookmarks)), m.width)))
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))

	bodyH := max(m.height-4, 3)
	if m.bookmarksLoading {
		out = append(out, dim.Render("  [INFO] Loading cloud bookmarks..."))
	} else if len(m.bookmarks) == 0 {
		out = append(out, dim.Render("  [INFO] No bookmarks yet. Press B while reading to save one."))
	} else {
		start := 0
		if m.bookmarkCursor >= bodyH {
			start = m.bookmarkCursor - bodyH + 1
		}
		end := min(len(m.bookmarks), start+bodyH)
		for i := start; i < end; i++ {
			bm := m.bookmarks[i]
			mark := "  "
			if i == m.bookmarkCursor {
				mark = "> "
			}
			name := disguise.MaskTitle(bm.BookName, bm.BookName, m.cfg.MaskBookTitles, m.cfg.BookAliases)
			snippet := strings.ReplaceAll(bm.BookText, "\n", " ")
			line := fmt.Sprintf("%s%s [%d] %s — %s", mark, reader.PadWidth(name, 18), int(bm.ChapterIndex)+1, bm.ChapterName, snippet)
			line = reader.TruncateWidth(line, m.width)
			if i == m.bookmarkCursor {
				out = append(out, sel.Render(reader.PadWidth(line, m.width)))
			} else {
				out = append(out, norm.Render(line))
			}
		}
	}

	for len(out) < m.height-2 {
		out = append(out, "")
	}
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))
	out = append(out, dim.Render(reader.TruncateWidth("[Enter]Jump  [d]Delete  [r]Refresh  [Esc]Back  [`]Boss", m.width)))
	return strings.Join(out, "\n")
}

// --- In-Book Content Search ---

func (m *AppModel) cmdSearchBookContent(appendMore bool) tea.Cmd {
	kw := strings.TrimSpace(m.bookSearchInput.Value())
	if kw == "" || m.currentBook.BookURL == "" {
		return nil
	}
	m.bookSearchBusy = true
	lastIdx := -1
	if appendMore {
		lastIdx = m.bookSearchLast
	}

	if m.demoMode {
		m.bookSearchBusy = false
		return func() tea.Msg {
			return contentSearchMsg{
				res: &api.ContentSearchResult{
					LastIndex: 1,
					List: []api.ContentSearchHit{
						{ChapterIndex: 0, ChapterTitle: "第一章 山边小村", Text: "演示命中：" + kw, Pos: 0},
					},
				},
				append: appendMore,
			}
		}
	}

	bookURL := m.currentBook.BookURL
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := m.client.SearchBookContent(ctx, bookURL, kw, lastIdx)
		return contentSearchMsg{res: res, append: appendMore, err: err}
	}
}

func (m *AppModel) updateBookSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.bookSearchTyping {
		switch k {
		case "enter":
			m.bookSearchTyping = false
			m.bookSearchInput.Blur()
			return m, m.cmdSearchBookContent(false)
		case "esc":
			m.bookSearchTyping = false
			m.bookSearchInput.Blur()
			if len(m.bookSearchHits) == 0 {
				m.view = viewReader
			}
			return m, nil
		default:
			var cmd tea.Cmd
			m.bookSearchInput, cmd = m.bookSearchInput.Update(msg)
			return m, cmd
		}
	}

	switch k {
	case "/", "ctrl+f":
		m.bookSearchTyping = true
		m.bookSearchInput.Focus()
	case "j", "down":
		if len(m.bookSearchHits) > 0 && m.bookSearchCursor < len(m.bookSearchHits)-1 {
			m.bookSearchCursor++
		}
	case "k", "up":
		if m.bookSearchCursor > 0 {
			m.bookSearchCursor--
		}
	case "L":
		if !m.bookSearchBusy {
			return m, m.cmdSearchBookContent(true)
		}
	case "enter":
		if len(m.bookSearchHits) > 0 && m.bookSearchCursor < len(m.bookSearchHits) {
			hit := m.bookSearchHits[m.bookSearchCursor]
			m.view = viewReader
			return m, m.gotoChapter(int(hit.ChapterIndex), int(hit.Pos))
		}
	case "q", "esc":
		m.view = viewReader
	}
	return m, nil
}

func (m *AppModel) viewBookSearch() string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	norm := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	sel := lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Background(lipgloss.Color("236"))
	if m.cfg.LowColorMode {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		norm = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		sel = lipgloss.NewStyle().Reverse(true)
	}

	var out []string
	busy := ""
	if m.bookSearchBusy {
		busy = " [GREPPING...]"
	}
	out = append(out, dim.Render(reader.TruncateWidth(fmt.Sprintf("GREP CONTENT // %d matches%s", len(m.bookSearchHits), busy), m.width)))
	out = append(out, norm.Render("Pattern: ")+m.bookSearchInput.View())
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))

	bodyH := max(m.height-5, 3)
	if len(m.bookSearchHits) == 0 {
		if m.bookSearchBusy {
			out = append(out, dim.Render("  [INFO] Scanning chapters on server..."))
		} else {
			out = append(out, dim.Render("  [INFO] Enter keyword to grep inside current book."))
		}
	} else {
		start := 0
		if m.bookSearchCursor >= bodyH {
			start = m.bookSearchCursor - bodyH + 1
		}
		end := min(len(m.bookSearchHits), start+bodyH)
		for i := start; i < end; i++ {
			h := m.bookSearchHits[i]
			mark := "  "
			if i == m.bookSearchCursor {
				mark = "> "
			}
			line := fmt.Sprintf("%s[%04d] %s | %s", mark, int(h.ChapterIndex)+1, h.ChapterTitle, strings.ReplaceAll(h.Text, "\n", " "))
			line = reader.TruncateWidth(line, m.width)
			if i == m.bookSearchCursor {
				out = append(out, sel.Render(reader.PadWidth(line, m.width)))
			} else {
				out = append(out, norm.Render(line))
			}
		}
	}

	for len(out) < m.height-2 {
		out = append(out, "")
	}
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))
	out = append(out, dim.Render(reader.TruncateWidth("[Enter]Jump  [/]NewSearch  [L]LoadMore  [Esc]Back  [`]Boss", m.width)))
	return strings.Join(out, "\n")
}
