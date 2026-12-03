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

func (m *AppModel) filteredBooks() []api.Book {
	q := strings.ToLower(strings.TrimSpace(m.shelfFilter.Value()))
	out := make([]api.Book, 0, len(m.books))
	for _, b := range m.books {
		if m.activeGroup != 0 {
			// Reader3 stores group membership as a bitmask on book.Group when > 0
			g := int64(b.Group)
			if g != m.activeGroup && (g&m.activeGroup) == 0 {
				continue
			}
		}
		if q != "" {
			hay := strings.ToLower(b.Name + " " + b.Author + " " + b.OriginName + " " +
				disguise.MaskTitle(b.BookURL, b.Name, true, m.cfg.BookAliases))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, b)
	}
	return out
}

func (m *AppModel) updateShelf(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.filtering {
		switch k {
		case "esc", "enter":
			m.filtering = false
			m.shelfFilter.Blur()
			m.shelfCursor = 0
			return m, nil
		default:
			var cmd tea.Cmd
			m.shelfFilter, cmd = m.shelfFilter.Update(msg)
			m.shelfCursor = 0
			return m, cmd
		}
	}

	books := m.filteredBooks()
	switch k {
	case "j", "down":
		if len(books) > 0 {
			m.shelfCursor = (m.shelfCursor + 1) % len(books)
		}
	case "k", "up":
		if len(books) > 0 {
			m.shelfCursor = (m.shelfCursor - 1 + len(books)) % len(books)
		}
	case "g":
		m.shelfCursor = 0
	case "G":
		if len(books) > 0 {
			m.shelfCursor = len(books) - 1
		}
	case "enter", "l", "right":
		if len(books) > 0 && m.shelfCursor < len(books) {
			return m, m.openBook(books[m.shelfCursor])
		}
	case "tab":
		m.cycleShelfGroup()
	case "f":
		m.filtering = true
		m.shelfFilter.Focus()
	case "m":
		m.cfg.MaskBookTitles = !m.cfg.MaskBookTitles
		_ = m.cfg.Save(m.dataDir)
	case "r":
		m.shelfLoading = true
		m.setStatus("syncing shelf...", false)
		return m, m.cmdLoadShelf(true)
	case "/", "ctrl+f":
		m.prevView = viewShelf
		m.view = viewSearch
		m.searchTyping = true
		m.searchInput.Focus()
		return m, nil
	case "b":
		m.prevView = viewShelf
		m.view = viewBookmarks
		m.bookmarksLoading = true
		return m, m.cmdLoadBookmarks()
	case ",":
		m.prevView = viewShelf
		m.view = viewSettings
		return m, nil
	case "L":
		// Switch account / re-login
		m.view = viewLogin
		m.loginErr = ""
		return m, nil
	case "d":
		if len(books) > 0 && m.shelfCursor < len(books) && !m.demoMode {
			target := books[m.shelfCursor]
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				err := m.client.DeleteBook(ctx, target)
				return bookActionMsg{message: "removed item", reload: true, err: err}
			}
		}
	case "C":
		if len(books) > 0 && m.shelfCursor < len(books) && !m.demoMode {
			target := books[m.shelfCursor]
			m.setStatus("requesting server cache...", false)
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				err := m.client.CacheBookOnServer(ctx, []string{target.BookURL})
				return bookActionMsg{message: "server cache queued", err: err}
			}
		}
	case "?":
		m.showHelp = true
	case "q":
		m.flushProgressSyncBestEffort()
		return m, tea.Quit
	}
	return m, nil
}

func (m *AppModel) cycleShelfGroup() {
	if len(m.groups) == 0 {
		m.activeGroup = 0
		return
	}
	ids := []int64{0}
	for _, g := range m.groups {
		id := int64(g.GroupID)
		if id > 0 {
			ids = append(ids, id)
		}
	}
	curIdx := 0
	for i, id := range ids {
		if id == m.activeGroup {
			curIdx = i
			break
		}
	}
	m.activeGroup = ids[(curIdx+1)%len(ids)]
	m.shelfCursor = 0
}

func (m *AppModel) activeGroupName() string {
	if m.activeGroup == 0 {
		return "ALL"
	}
	for _, g := range m.groups {
		if int64(g.GroupID) == m.activeGroup {
			return g.GroupName
		}
	}
	return fmt.Sprintf("GRP-%d", m.activeGroup)
}

func (m *AppModel) openBook(book api.Book) tea.Cmd {
	m.currentBook = book
	m.cfg.LastBookURL = book.BookURL
	_ = m.cfg.Save(m.dataDir)

	idx, pos, src := m.progress.ResolvePosition(book)
	m.chapterIndex = idx
	m.pendingCharPos = pos
	m.chapters = nil
	m.rawChapterText = ""
	m.wrappedLines = nil
	m.lineOffset = 0
	m.chapterLoading = true
	m.view = viewReader
	m.setStatus("pos:"+src, false)

	return m.cmdLoadCatalog(book, false)
}

func (m *AppModel) viewShelf() string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	norm := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	sel := lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Background(lipgloss.Color("236"))
	if m.cfg.LowColorMode {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		norm = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		sel = lipgloss.NewStyle().Reverse(true)
	}

	var out []string
	header := fmt.Sprintf("C:\\Users\\Admin> windiag /list --group=%s --count=%d", m.activeGroupName(), len(m.books))
	if m.shelfLoading {
		header += " [SCANNING...]"
	}
	out = append(out, dim.Render(reader.TruncateWidth(header, m.width)))
	if m.filtering || m.shelfFilter.Value() != "" {
		out = append(out, norm.Render("Filter: ")+m.shelfFilter.View())
	} else {
		out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))
	}

	books := m.filteredBooks()
	// Table header disguised as Windows service/package list
	cols := fmt.Sprintf("  %-26s %-10s %-14s %s", "MODULE", "STATE", "PROGRESS", "DETAIL")
	out = append(out, dim.Render(reader.TruncateWidth(cols, m.width)))

	bodyHeight := m.height - 5
	if bodyHeight < 3 {
		bodyHeight = 3
	}

	if len(books) == 0 {
		if m.shelfLoading {
			out = append(out, dim.Render("  [INFO] Loading remote inventory..."))
		} else {
			out = append(out, dim.Render("  [INFO] No entries matched. Press / to search remote catalog or r to refresh."))
		}
	} else {
		start := 0
		if m.shelfCursor >= bodyHeight {
			start = m.shelfCursor - bodyHeight + 1
		}
		end := min(len(books), start+bodyHeight)
		for i := start; i < end; i++ {
			b := books[i]
			// When masked, show office alias; on selected row show subtle real title if desired or keep alias
			displayName := disguise.MaskTitle(b.BookURL, b.Name, m.cfg.MaskBookTitles, m.cfg.BookAliases)
			total := int(b.TotalChapterNum)
			cur := int(b.DurChapterIndex) + 1
			if local, ok := m.progress.Get(b.BookURL); ok && local.ChapterIndex+1 > cur {
				cur = local.ChapterIndex + 1
			}
			prog := fmt.Sprintf("%d/%d", cur, max(total, cur))
			state := "READY"
			if total > 0 && cur < total {
				state = fmt.Sprintf("+%d", total-cur)
			}

			detail := b.DurChapterTitle
			if m.cfg.MaskBookTitles {
				if i == m.shelfCursor {
					detail = b.Name
					if b.Author != "" {
						detail += " / " + b.Author
					}
				} else {
					detail = fmt.Sprintf("pkg-rev-%04d", max(total, 1))
				}
			} else if detail == "" {
				detail = b.LatestChapterTitle
			}

			marker := "  "
			if i == m.shelfCursor {
				marker = "> "
			}
			line := fmt.Sprintf("%s%s %s %s %s",
				marker,
				reader.PadWidth(displayName, 26),
				reader.PadWidth(state, 10),
				reader.PadWidth(prog, 14),
				detail,
			)
			line = reader.TruncateWidth(line, m.width)
			if i == m.shelfCursor {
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
	footer := fmt.Sprintf("[Enter]Open  [/]Search  [Tab]Group  [m]Mask:%v  [r]Sync  [b]Marks  [,]Cfg  [`]Boss  [?]Help",
		m.cfg.MaskBookTitles)
	if m.statusMsg != "" {
		footer = m.statusMsg + " | " + footer
	}
	out = append(out, dim.Render(reader.TruncateWidth(footer, m.width)))
	return strings.Join(out, "\n")
}
