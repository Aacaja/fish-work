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

func waitSearchStream(ch <-chan sseSearchBatchMsg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return sseSearchBatchMsg{isEnd: true}
		}
		return msg
	}
}

func (m *AppModel) startGlobalSearch(reset bool) tea.Cmd {
	kw := strings.TrimSpace(m.searchInput.Value())
	if kw == "" {
		return nil
	}
	if m.searchCancel != nil {
		m.searchCancel()
		m.searchCancel = nil
	}
	m.searchSessionID++
	sid := m.searchSessionID
	if reset {
		m.searchResults = nil
		m.searchCursor = 0
		m.searchLastIdx = -1
		m.searchPage = 1
		m.searchIsEnd = false
	} else {
		m.searchPage++
	}
	m.searchBusy = true

	if m.demoMode {
		m.searchBusy = false
		m.searchResults = demoBooks()
		m.searchIsEnd = true
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	m.searchCancel = cancel
	ch := make(chan sseSearchBatchMsg, 32)
	m.searchStreamCh = ch

	lastIdx := m.searchLastIdx
	page := m.searchPage

	go func() {
		defer close(ch)
		nextIdx, isEnd, err := m.client.SearchBookMultiSSE(ctx, kw, lastIdx, page, 4, func(batch api.SSEBatch) {
			select {
			case ch <- sseSearchBatchMsg{
				sessionID: sid,
				books:     batch.Books,
				lastIndex: batch.LastIndex,
				isEnd:     false,
			}:
			case <-ctx.Done():
			}
		})
		select {
		case ch <- sseSearchBatchMsg{
			sessionID: sid,
			lastIndex: nextIdx,
			isEnd:     true || isEnd,
			err:       err,
		}:
		case <-ctx.Done():
		}
	}()

	return waitSearchStream(ch)
}

func (m *AppModel) appendUniqueSearchResults(incoming []api.Book) {
	seen := make(map[string]struct{}, len(m.searchResults))
	for _, b := range m.searchResults {
		seen[b.BookURL+"|"+b.Origin] = struct{}{}
	}
	for _, b := range incoming {
		key := b.BookURL + "|" + b.Origin
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		m.searchResults = append(m.searchResults, b)
	}
}

func (m *AppModel) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.searchTyping {
		switch k {
		case "enter":
			m.searchTyping = false
			m.searchInput.Blur()
			return m, m.startGlobalSearch(true)
		case "esc":
			m.searchTyping = false
			m.searchInput.Blur()
			if len(m.searchResults) == 0 {
				m.view = viewShelf
			}
			return m, nil
		default:
			var cmd tea.Cmd
			m.searchInput, cmd = m.searchInput.Update(msg)
			return m, cmd
		}
	}

	switch k {
	case "/", "ctrl+f":
		m.searchTyping = true
		m.searchInput.Focus()
	case "j", "down":
		if len(m.searchResults) > 0 && m.searchCursor < len(m.searchResults)-1 {
			m.searchCursor++
		}
	case "k", "up":
		if m.searchCursor > 0 {
			m.searchCursor--
		}
	case "L":
		if !m.searchBusy && strings.TrimSpace(m.searchInput.Value()) != "" {
			return m, m.startGlobalSearch(false)
		}
	case "a":
		if len(m.searchResults) > 0 && m.searchCursor < len(m.searchResults) && !m.demoMode {
			chosen := m.searchResults[m.searchCursor]
			m.setStatus("adding to shelf...", false)
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				_, err := m.client.SaveBook(ctx, chosen)
				return bookActionMsg{message: "added to shelf", reload: true, err: err}
			}
		}
	case "enter":
		if len(m.searchResults) > 0 && m.searchCursor < len(m.searchResults) {
			chosen := m.searchResults[m.searchCursor]
			if m.searchCancel != nil {
				m.searchCancel()
			}
			m.searchBusy = false
			if !m.demoMode {
				// Save to shelf automatically so Reader3 progress sync works cleanly, then open
				return m, tea.Batch(
					func() tea.Msg {
						ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
						defer cancel()
						_, err := m.client.SaveBook(ctx, chosen)
						return bookActionMsg{message: "saved & opened", reload: true, err: err}
					},
					m.openBook(chosen),
				)
			}
			return m, m.openBook(chosen)
		}
	case "q", "esc":
		if m.searchCancel != nil {
			m.searchCancel()
			m.searchCancel = nil
		}
		m.searchBusy = false
		m.view = viewShelf
	}
	return m, nil
}

func (m *AppModel) viewSearch() string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	norm := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	sel := lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Background(lipgloss.Color("236"))
	if m.cfg.LowColorMode {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		norm = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		sel = lipgloss.NewStyle().Reverse(true)
	}

	var out []string
	status := ""
	if m.searchBusy {
		status = " [STREAMING...]"
	}
	out = append(out, dim.Render(reader.TruncateWidth(fmt.Sprintf("REMOTE QUERY // %d hits%s", len(m.searchResults), status), m.width)))
	out = append(out, norm.Render("Query: ")+m.searchInput.View())
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))

	bodyH := max(m.height-5, 3)
	if len(m.searchResults) == 0 {
		if m.searchBusy {
			out = append(out, dim.Render("  [INFO] Querying remote sources via SSE..."))
		} else {
			out = append(out, dim.Render("  [INFO] Type keyword and press Enter to search."))
		}
	} else {
		start := 0
		if m.searchCursor >= bodyH {
			start = m.searchCursor - bodyH + 1
		}
		end := min(len(m.searchResults), start+bodyH)
		for i := start; i < end; i++ {
			b := m.searchResults[i]
			mark := "  "
			if i == m.searchCursor {
				mark = "> "
			}
			src := b.OriginName
			if src == "" {
				src = b.Origin
			}
			line := fmt.Sprintf("%s%s  %s  [%s]  %s",
				mark,
				reader.PadWidth(b.Name, 22),
				reader.PadWidth(b.Author, 12),
				reader.TruncateWidth(src, 14),
				b.LatestChapterTitle,
			)
			line = reader.TruncateWidth(line, m.width)
			if i == m.searchCursor {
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
	out = append(out, dim.Render(reader.TruncateWidth("[Enter]Open+Add  [a]AddOnly  [/]NewQuery  [L]LoadMore  [Esc]Back  [`]Boss", m.width)))
	return strings.Join(out, "\n")
}
