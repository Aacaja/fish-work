package tui

import (
	"fmt"
	"strings"

	"github.com/Aacaja/fish-work/internal/api"
	"github.com/Aacaja/fish-work/internal/disguise"
	"github.com/Aacaja/fish-work/internal/reader"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type indexedChapter struct {
	Index int
	Item  api.Chapter
}

func (m *AppModel) filteredChapters() []indexedChapter {
	q := strings.ToLower(strings.TrimSpace(m.catalogFilter.Value()))
	out := make([]indexedChapter, 0, len(m.chapters))
	for i, ch := range m.chapters {
		if q != "" && !strings.Contains(strings.ToLower(ch.Title), q) && !strings.Contains(fmt.Sprintf("%d", i+1), q) {
			continue
		}
		out = append(out, indexedChapter{Index: i, Item: ch})
	}
	return out
}

func (m *AppModel) updateCatalog(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.catalogTyping {
		switch k {
		case "esc", "enter":
			m.catalogTyping = false
			m.catalogFilter.Blur()
			m.catalogCursor = 0
			return m, nil
		default:
			var cmd tea.Cmd
			m.catalogFilter, cmd = m.catalogFilter.Update(msg)
			m.catalogCursor = 0
			return m, cmd
		}
	}

	items := m.filteredChapters()
	pageStep := max(m.height-6, 5)
	switch k {
	case "j", "down":
		if len(items) > 0 && m.catalogCursor < len(items)-1 {
			m.catalogCursor++
		}
	case "k", "up":
		if m.catalogCursor > 0 {
			m.catalogCursor--
		}
	case "pgdown", " ":
		if len(items) > 0 {
			m.catalogCursor = min(len(items)-1, m.catalogCursor+pageStep)
		}
	case "pgup":
		m.catalogCursor = max(0, m.catalogCursor-pageStep)
	case "g":
		m.catalogCursor = 0
	case "G":
		if len(items) > 0 {
			m.catalogCursor = len(items) - 1
		}
	case "/", "ctrl+f":
		m.catalogTyping = true
		m.catalogFilter.Focus()
	case "r":
		m.setStatus("refreshing toc...", false)
		return m, m.cmdLoadCatalog(m.currentBook, true)
	case "enter":
		if len(items) > 0 && m.catalogCursor < len(items) {
			chosen := items[m.catalogCursor]
			m.view = viewReader
			return m, m.gotoChapter(chosen.Index, 0)
		}
	case "q", "esc":
		m.view = viewReader
	}
	return m, nil
}

func (m *AppModel) viewCatalog() string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	norm := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	sel := lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Background(lipgloss.Color("236"))
	if m.cfg.LowColorMode {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		norm = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		sel = lipgloss.NewStyle().Reverse(true)
	}

	items := m.filteredChapters()
	if m.catalogCursor >= len(items) {
		m.catalogCursor = max(0, len(items)-1)
	}

	var out []string
	title := disguise.MaskTitle(m.currentBook.BookURL, m.currentBook.Name, m.cfg.MaskBookTitles, m.cfg.BookAliases)
	out = append(out, dim.Render(reader.TruncateWidth(fmt.Sprintf("INDEX // %s (%d segments)", title, len(m.chapters)), m.width)))
	if m.catalogTyping || m.catalogFilter.Value() != "" {
		out = append(out, norm.Render("Filter: ")+m.catalogFilter.View())
	} else {
		out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))
	}

	bodyH := max(m.height-4, 3)
	start := 0
	if m.catalogCursor >= bodyH {
		start = m.catalogCursor - bodyH + 1
	}
	end := min(len(items), start+bodyH)

	for i := start; i < end; i++ {
		it := items[i]
		mark := "  "
		if it.Index == m.chapterIndex {
			mark = "* "
		}
		if i == m.catalogCursor {
			mark = "> "
		}
		line := fmt.Sprintf("%s[%04d] %s", mark, it.Index+1, it.Item.Title)
		line = reader.TruncateWidth(line, m.width)
		if i == m.catalogCursor {
			out = append(out, sel.Render(reader.PadWidth(line, m.width)))
		} else {
			out = append(out, norm.Render(line))
		}
	}

	for len(out) < m.height-2 {
		out = append(out, "")
	}
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))
	out = append(out, dim.Render(reader.TruncateWidth("[Enter]Jump  [/]Filter  [r]Refresh  [g/G]Top/End  [Esc]Back  [`]Boss", m.width)))
	return strings.Join(out, "\n")
}
