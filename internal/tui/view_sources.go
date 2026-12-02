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

func waitSourceStream(ch <-chan sseSourceBatchMsg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return sseSourceBatchMsg{isEnd: true}
		}
		return msg
	}
}

func (m *AppModel) startSourceSearch() tea.Cmd {
	if m.sourceCancel != nil {
		m.sourceCancel()
		m.sourceCancel = nil
	}
	m.sourceSessionID++
	sid := m.sourceSessionID
	m.sourceResults = nil
	m.sourceCursor = 0
	m.sourceLastIdx = -1
	m.sourceIsEnd = false
	m.sourceBusy = true

	if m.demoMode {
		m.sourceBusy = false
		m.sourceResults = []api.Book{
			{BookURL: m.currentBook.BookURL, Origin: "demo-src-1", OriginName: "演示源A（当前）", LatestChapterTitle: "第三章 墨大夫"},
			{BookURL: m.currentBook.BookURL, Origin: "demo-src-2", OriginName: "演示源B（备用）", LatestChapterTitle: "第三章 墨大夫"},
		}
		m.sourceIsEnd = true
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	m.sourceCancel = cancel
	ch := make(chan sseSourceBatchMsg, 32)
	m.sourceStreamCh = ch

	bookURL := m.currentBook.BookURL
	go func() {
		defer close(ch)
		nextIdx, isEnd, err := m.client.SearchBookSourceSSE(ctx, bookURL, -1, 4, func(batch api.SSEBatch) {
			select {
			case ch <- sseSourceBatchMsg{
				sessionID: sid,
				books:     batch.Books,
				lastIndex: batch.LastIndex,
				isEnd:     false,
			}:
			case <-ctx.Done():
			}
		})
		select {
		case ch <- sseSourceBatchMsg{
			sessionID: sid,
			lastIndex: nextIdx,
			isEnd:     true || isEnd,
			err:       err,
		}:
		case <-ctx.Done():
		}
	}()

	return waitSourceStream(ch)
}

func (m *AppModel) appendUniqueSourceResults(incoming []api.Book) {
	seen := make(map[string]struct{}, len(m.sourceResults))
	for _, b := range m.sourceResults {
		seen[b.BookURL+"|"+b.Origin] = struct{}{}
	}
	for _, b := range incoming {
		key := b.BookURL + "|" + b.Origin
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		m.sourceResults = append(m.sourceResults, b)
	}
}

func (m *AppModel) updateSources(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "j", "down":
		if len(m.sourceResults) > 0 && m.sourceCursor < len(m.sourceResults)-1 {
			m.sourceCursor++
		}
	case "k", "up":
		if m.sourceCursor > 0 {
			m.sourceCursor--
		}
	case "r":
		return m, m.startSourceSearch()
	case "enter":
		if len(m.sourceResults) > 0 && m.sourceCursor < len(m.sourceResults) {
			chosen := m.sourceResults[m.sourceCursor]
			if m.sourceCancel != nil {
				m.sourceCancel()
				m.sourceCancel = nil
			}
			m.sourceBusy = false
			if m.demoMode {
				m.view = viewReader
				m.setStatus("switched (demo)", false)
				return m, nil
			}
			oldURL := m.currentBook.BookURL
			m.setStatus("switching source...", false)
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				updated, err := m.client.SetBookSource(ctx, oldURL, chosen.BookURL, chosen.Origin)
				return sourceSwitchedMsg{book: updated, err: err}
			}
		}
	case "q", "esc":
		if m.sourceCancel != nil {
			m.sourceCancel()
			m.sourceCancel = nil
		}
		m.sourceBusy = false
		m.view = viewReader
	}
	return m, nil
}

func (m *AppModel) viewSources() string {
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
	if m.sourceBusy {
		status = " [SCANNING...]"
	}
	title := disguise.MaskTitle(m.currentBook.BookURL, m.currentBook.Name, m.cfg.MaskBookTitles, m.cfg.BookAliases)
	out = append(out, dim.Render(reader.TruncateWidth(fmt.Sprintf("UPSTREAM MIRRORS // %s (%d)%s", title, len(m.sourceResults), status), m.width)))
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))

	bodyH := max(m.height-4, 3)
	if len(m.sourceResults) == 0 {
		out = append(out, dim.Render("  [INFO] Probing available mirrors..."))
	} else {
		start := 0
		if m.sourceCursor >= bodyH {
			start = m.sourceCursor - bodyH + 1
		}
		end := min(len(m.sourceResults), start+bodyH)
		for i := start; i < end; i++ {
			b := m.sourceResults[i]
			mark := "  "
			if b.Origin == m.currentBook.Origin {
				mark = "* "
			}
			if i == m.sourceCursor {
				mark = "> "
			}
			srcName := b.OriginName
			if srcName == "" {
				srcName = b.Origin
			}
			line := fmt.Sprintf("%s%s  %s", mark, reader.PadWidth(srcName, 24), b.LatestChapterTitle)
			line = reader.TruncateWidth(line, m.width)
			if i == m.sourceCursor {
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
	out = append(out, dim.Render(reader.TruncateWidth("[Enter]SwitchSource  [r]Rescan  [Esc]Back  [`]Boss", m.width)))
	return strings.Join(out, "\n")
}
