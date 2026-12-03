package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"windiag/internal/api"
	"windiag/internal/disguise"
	"windiag/internal/reader"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m *AppModel) readerContentBox() (boxWidth int, bodyLines int) {
	if m.cfg.DocMode {
		return m.docPanelWidth(), m.docPanelLines()
	}
	boxWidth = m.width
	if m.cfg.ContentWidth > 0 && m.cfg.ContentWidth < boxWidth {
		boxWidth = m.cfg.ContentWidth
	}
	if boxWidth < 24 {
		boxWidth = max(m.width, 24)
	}

	// Reserve 2 lines (header + footer) normally, or compact lines when user shrinks height.
	avail := m.height - 2
	if avail < 3 {
		avail = 3
	}
	if m.cfg.CompactLines > 0 && m.cfg.CompactLines < avail {
		bodyLines = m.cfg.CompactLines
	} else {
		bodyLines = avail
	}
	return boxWidth, bodyLines
}

func (m *AppModel) relayoutKeepingPos() {
	curRune := m.currentCharPos()
	m.relayoutWithTargetRune(curRune)
}

func (m *AppModel) relayoutWithTargetRune(targetRune int) {
	boxW, _ := m.readerContentBox()
	var textW int
	var indent bool
	if m.cfg.DocMode {
		textW = boxW
		indent = false
	} else {
		theme := disguise.ThemeID(m.cfg.DisguiseTheme)
		prefixW := disguise.PrefixWidth(theme, boxW)
		textW = boxW - prefixW - 1
		indent = theme == disguise.ThemeManPage || theme == disguise.ThemeOfficeCMD
	}
	if textW < 16 {
		textW = 16
	}
	m.wrappedLines, m.totalRunes = reader.LayoutChapter(m.rawChapterText, textW, indent)
	m.lineOffset = reader.LineForRuneOffset(m.wrappedLines, targetRune)
	m.clampScroll()
}

func (m *AppModel) clampScroll() {
	maxOff := len(m.wrappedLines) - 1
	if maxOff < 0 {
		maxOff = 0
	}
	if m.lineOffset < 0 {
		m.lineOffset = 0
	}
	if m.lineOffset > maxOff {
		m.lineOffset = maxOff
	}
}

// pageDown turns forward by an exact full viewport height with ZERO overlapping lines.
func (m *AppModel) pageDown() tea.Cmd {
	if len(m.wrappedLines) == 0 {
		return nil
	}
	_, bodyH := m.readerContentBox()
	if bodyH < 1 {
		bodyH = 1
	}
	next := m.lineOffset + bodyH
	if next >= len(m.wrappedLines) {
		return m.gotoChapter(m.chapterIndex+1, 0)
	}
	m.lineOffset = next
	m.recordLocalProgress(true)
	return nil
}

// pageUp turns backward by an exact full viewport height with ZERO overlapping lines.
func (m *AppModel) pageUp() tea.Cmd {
	if len(m.wrappedLines) == 0 {
		return nil
	}
	_, bodyH := m.readerContentBox()
	if bodyH < 1 {
		bodyH = 1
	}
	if m.lineOffset <= 0 {
		if m.chapterIndex > 0 {
			return m.gotoChapter(m.chapterIndex-1, 0)
		}
		return nil
	}
	m.lineOffset -= bodyH
	if m.lineOffset < 0 {
		m.lineOffset = 0
	}
	m.recordLocalProgress(true)
	return nil
}

func (m *AppModel) scrollDown(lines int) tea.Cmd {
	if len(m.wrappedLines) == 0 {
		return nil
	}
	_, bodyH := m.readerContentBox()
	if m.lineOffset+bodyH >= len(m.wrappedLines) {
		// Reached bottom of chapter -> advance to next chapter automatically
		return m.gotoChapter(m.chapterIndex+1, 0)
	}
	m.lineOffset += lines
	if m.lineOffset >= len(m.wrappedLines) {
		m.lineOffset = len(m.wrappedLines) - 1
	}
	m.recordLocalProgress(true)
	return nil
}

func (m *AppModel) scrollUp(lines int) tea.Cmd {
	if len(m.wrappedLines) == 0 {
		return nil
	}
	if m.lineOffset <= 0 {
		if m.chapterIndex > 0 {
			return m.gotoChapter(m.chapterIndex-1, 0)
		}
		return nil
	}
	m.lineOffset -= lines
	if m.lineOffset < 0 {
		m.lineOffset = 0
	}
	m.recordLocalProgress(true)
	return nil
}

func (m *AppModel) gotoChapter(idx int, charPos int) tea.Cmd {
	if idx < 0 {
		m.setStatus("already first chapter", false)
		return nil
	}
	if len(m.chapters) > 0 && idx >= len(m.chapters) {
		m.setStatus("already last chapter", false)
		return nil
	}
	m.chapterIndex = idx
	m.pendingCharPos = charPos
	m.chapterLoading = true
	m.rawChapterText = ""
	m.wrappedLines = nil
	m.lineOffset = 0
	m.recordLocalProgress(true)
	return tea.Batch(
		m.cmdLoadChapter(m.currentBook.BookURL, idx, false),
		m.cmdSyncProgress(),
	)
}

func (m *AppModel) updateReader(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	_, bodyH := m.readerContentBox()
	docPageStep := max(m.height-8, 5)

	switch k {
	// Always control embedded novel box with Alt+Up / Alt+Down regardless of focus
	case "alt+down":
		return m, m.scrollDown(m.cfg.ScrollStep)
	case "alt+up":
		return m, m.scrollUp(m.cfg.ScrollStep)

	// Toggle focus between embedded novel box and MD document in DocMode
	case "tab":
		if m.cfg.DocMode {
			m.docFocusMD = !m.docFocusMD
			if m.docFocusMD {
				m.setStatus("focus:MD", false)
			} else {
				m.setStatus("focus:BOX", false)
			}
			return m, nil
		}

	// Global Markdown document scrolling in DocMode (always scrolls MD!)
	case "ctrl+d":
		if m.cfg.DocMode {
			m.scrollDoc(docPageStep)
			return m, nil
		}
		return m, m.pageDown()
	case "ctrl+u":
		if m.cfg.DocMode {
			m.scrollDoc(-docPageStep)
			return m, nil
		}
		return m, m.pageUp()

	case "j", "down":
		if m.cfg.DocMode && m.docFocusMD {
			m.scrollDoc(3)
			return m, nil
		}
		return m, m.scrollDown(m.cfg.ScrollStep)
	case "k", "up":
		if m.cfg.DocMode && m.docFocusMD {
			m.scrollDoc(-3)
			return m, nil
		}
		return m, m.scrollUp(m.cfg.ScrollStep)
	case "pgdown":
		if m.cfg.DocMode {
			m.scrollDoc(docPageStep)
			return m, nil
		}
		return m, m.pageDown()
	case "pgup":
		if m.cfg.DocMode {
			m.scrollDoc(-docPageStep)
			return m, nil
		}
		return m, m.pageUp()
	case " ", "f", "d":
		return m, m.pageDown()
	case "u":
		return m, m.pageUp()
	case "n", "right", "l":
		return m, m.gotoChapter(m.chapterIndex+1, 0)
	case "p", "left", "h":
		return m, m.gotoChapter(m.chapterIndex-1, 0)
	case "g":
		if m.cfg.DocMode && m.docFocusMD {
			m.docScroll = 0
			return m, nil
		}
		m.lineOffset = 0
		m.recordLocalProgress(true)
	case "G":
		if m.cfg.DocMode && m.docFocusMD {
			m.scrollDoc(100000)
			return m, nil
		}
		m.lineOffset = max(0, len(m.wrappedLines)-bodyH)
		m.recordLocalProgress(true)
	case "M":
		m.cfg.DocMode = !m.cfg.DocMode
		if m.cfg.DocMode {
			m.ensureFallbackDoc()
			m.setStatus("doc-panel:ON", false)
		} else {
			disguise.SetWindowTitle(m.cfg.WindowTitle)
			m.setStatus("doc-panel:OFF", false)
		}
		if m.rawChapterText != "" {
			m.relayoutKeepingPos()
		}
	case "O":
		m.prevView = viewReader
		m.view = viewDocPicker
		m.docPathTyping = len(m.docFiles) == 0
		if m.docPathTyping {
			m.docPathInput.Focus()
		}
		return m, nil
	case "P":
		if m.cfg.DocMode {
			m.cfg.DocBoxPos = nextStringCycle(allDocBoxPos, m.cfg.DocBoxPos)
			m.setStatus("pos:"+m.cfg.DocBoxPos, false)
		}
	case "V":
		if m.cfg.DocMode {
			m.docRawMode = !m.docRawMode
			m.ensureFallbackDoc()
			m.doc.Render(max(m.width-2, 24), m.cfg.LowColorMode, m.docRawMode)
			if m.docRawMode {
				m.setStatus("md:SOURCE", false)
			} else {
				m.setStatus("md:RENDERED", false)
			}
		}
	case "}":
		if m.cfg.DocMode {
			m.ensureFallbackDoc()
			if line, title, ok := m.doc.NextHeadingLine(m.docScroll); ok {
				m.docScroll = line
				m.setStatus("§ "+reader.TruncateWidth(title, 20), false)
			}
		}
	case "{":
		if m.cfg.DocMode {
			m.ensureFallbackDoc()
			if line, title, ok := m.doc.PrevHeadingLine(m.docScroll); ok {
				m.docScroll = line
				m.setStatus("§ "+reader.TruncateWidth(title, 20), false)
			}
		}
	case "t":
		if m.cfg.DocMode {
			m.cfg.DocBoxStyle = nextStringCycle(allDocBoxStyles, m.cfg.DocBoxStyle)
			m.setStatus("box:"+m.cfg.DocBoxStyle, false)
			return m, nil
		}
		next := disguise.NextTheme(m.cfg.DisguiseTheme)
		m.cfg.DisguiseTheme = string(next)
		if m.rawChapterText != "" {
			m.relayoutKeepingPos()
		}
		m.setStatus("style:"+string(next), false)
	case "m":
		m.cfg.MaskBookTitles = !m.cfg.MaskBookTitles
	case "[":
		w, _ := m.readerContentBox()
		w -= 6
		if w < 30 {
			w = 30
		}
		m.cfg.ContentWidth = w
		if m.rawChapterText != "" {
			m.relayoutKeepingPos()
		}
		m.setStatus(fmt.Sprintf("width:%d", w), false)
	case "]":
		if m.cfg.ContentWidth == 0 {
			m.cfg.ContentWidth = m.width
		}
		m.cfg.ContentWidth += 6
		if m.cfg.ContentWidth >= m.width {
			m.cfg.ContentWidth = 0
		}
		if m.rawChapterText != "" {
			m.relayoutKeepingPos()
		}
		m.setStatus("width adjusted", false)
	case "-":
		if m.cfg.DocMode {
			m.cfg.DocBoxLines = max(3, m.cfg.DocBoxLines-1)
			m.clampScroll()
			m.setStatus(fmt.Sprintf("panel:%d rows", m.cfg.DocBoxLines), false)
			return m, nil
		}
		_, curH := m.readerContentBox()
		nh := curH - 2
		if nh < 3 {
			nh = 3
		}
		m.cfg.CompactLines = nh
		m.clampScroll()
		m.setStatus(fmt.Sprintf("rows:%d", nh), false)
	case "+", "=":
		if m.cfg.DocMode {
			m.cfg.DocBoxLines = min(max(m.height-8, 3), m.cfg.DocBoxLines+1)
			m.clampScroll()
			m.setStatus(fmt.Sprintf("panel:%d rows", m.cfg.DocBoxLines), false)
			return m, nil
		}
		if m.cfg.CompactLines > 0 {
			m.cfg.CompactLines += 2
			if m.cfg.CompactLines >= m.height-2 {
				m.cfg.CompactLines = 0
			}
			m.clampScroll()
		}
	case "0":
		m.cfg.ContentWidth = 0
		m.cfg.CompactLines = 0
		if m.cfg.DocMode {
			m.cfg.DocBoxLines = 5
		}
		if m.rawChapterText != "" {
			m.relayoutKeepingPos()
		}
		m.setStatus("layout reset", false)
	case "a":
		m.autoScrollOn = !m.autoScrollOn
		if m.autoScrollOn {
			if m.cfg.AutoScrollSec <= 0 {
				m.cfg.AutoScrollSec = 4
			}
			m.setStatus(fmt.Sprintf("auto:%ds", m.cfg.AutoScrollSec), false)
			return m, scheduleAutoScrollTick(m.cfg.AutoScrollSec)
		}
		m.setStatus("auto:off", false)
	case "c":
		m.prevView = viewReader
		m.view = viewCatalog
		m.catalogCursor = m.chapterIndex
		m.catalogFilter.SetValue("")
		m.catalogTyping = false
		return m, nil
	case "s":
		m.prevView = viewReader
		m.view = viewSources
		return m, m.startSourceSearch()
	case "/", "ctrl+f":
		m.prevView = viewReader
		m.view = viewBookSearch
		m.bookSearchTyping = true
		m.bookSearchInput.Focus()
		return m, nil
	case "b":
		m.prevView = viewReader
		m.view = viewBookmarks
		m.bookmarksLoading = true
		return m, m.cmdLoadBookmarks()
	case "B":
		return m, m.cmdAddCurrentBookmark()
	case "R":
		m.chapterLoading = true
		m.setStatus("refreshing...", false)
		return m, m.cmdLoadChapter(m.currentBook.BookURL, m.chapterIndex, true)
	case "S":
		m.syncState = "SYNC"
		m.recordLocalProgress(false)
		return m, m.cmdSyncProgress()
	case ",":
		m.prevView = viewReader
		m.view = viewSettings
		return m, nil
	case "?":
		m.showHelp = true
	case "q", "esc":
		m.autoScrollOn = false
		cmd := m.cmdSyncProgress()
		m.view = viewShelf
		return m, cmd
	}
	return m, nil
}

func (m *AppModel) cmdAddCurrentBookmark() tea.Cmd {
	snippet := ""
	if m.lineOffset >= 0 && m.lineOffset < len(m.wrappedLines) {
		snippet = strings.TrimSpace(m.wrappedLines[m.lineOffset].Text)
	}
	if snippet == "" {
		snippet = m.currentChapterTitle()
	}
	bm := api.Bookmark{
		Time:         api.FlexInt64(time.Now().UnixMilli()),
		BookName:     m.currentBook.Name,
		BookAuthor:   m.currentBook.Author,
		ChapterIndex: api.FlexInt64(m.chapterIndex),
		ChapterPos:   api.FlexInt64(m.currentCharPos()),
		ChapterName:  m.currentChapterTitle(),
		BookText:     snippet,
		Content:      "",
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		err := m.client.SaveBookmark(ctx, bm)
		return bookActionMsg{message: "checkpoint saved", err: err}
	}
}

func (m *AppModel) viewReader() string {
	if m.cfg.DocMode {
		return m.viewReaderDocMode()
	}
	boxW, bodyH := m.readerContentBox()
	theme := disguise.ThemeID(m.cfg.DisguiseTheme)
	displayTitle := disguise.MaskTitle(m.currentBook.BookURL, m.currentBook.Name, m.cfg.MaskBookTitles, m.cfg.BookAliases)

	meta := disguise.RenderMeta{
		DisplayTitle: displayTitle,
		ChapterTitle: m.currentChapterTitle(),
		ChapterIndex: m.chapterIndex,
		ChapterTotal: max(len(m.chapters), int(m.currentBook.TotalChapterNum)),
		LineOffset:   m.lineOffset,
		TotalLines:   len(m.wrappedLines),
		SyncStatus:   m.syncState,
		AutoScroll:   m.autoScrollOn,
		Masked:       m.cfg.MaskBookTitles,
		CompactMode:  m.cfg.CompactLines > 0,
		LowColor:     m.cfg.LowColorMode,
		Hint:         m.statusMsg,
	}

	var out []string
	if m.cfg.CompactLines > 0 {
		padTop := m.height - (bodyH + 2)
		for i := 0; i < padTop; i++ {
			out = append(out, "")
		}
	}

	out = append(out, disguise.RenderHeader(theme, boxW, meta))

	if m.chapterLoading {
		dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
		out = append(out, dim.Render(reader.TruncateWidth("[INFO] Fetching remote diagnostic segment...", boxW)))
		for i := 1; i < bodyH; i++ {
			out = append(out, "")
		}
	} else {
		for row := 0; row < bodyH; row++ {
			idx := m.lineOffset + row
			if idx >= 0 && idx < len(m.wrappedLines) {
				out = append(out, disguise.RenderLine(theme, idx, m.wrappedLines[idx], boxW, m.cfg.LowColorMode, m.sessionStart))
			} else {
				out = append(out, "")
			}
		}
	}

	out = append(out, disguise.RenderFooter(theme, boxW, meta))
	return strings.Join(out, "\n")
}

func (m *AppModel) renderHelpOverlay() string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	hi := lipgloss.NewStyle().Foreground(lipgloss.Color("254")).Bold(true)
	norm := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	if m.cfg.LowColorMode {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		hi = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
		norm = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
	}

	lines := []string{
		hi.Render("  WinDiag Key Reference (Press ? / Esc / q to close)"),
		disguise.RenderDivider(m.width, m.cfg.LowColorMode),
		hi.Render("  [Global Controls]"),
		norm.Render("    ` (backtick)     Instant Standby Mode (hides panel in --doc mode)"),
		norm.Render("    Ctrl+R / 2x `    Resume from Standby (Tab switches standby screen)"),
		norm.Render("    Ctrl+X / Ctrl+C  Sync remote state and exit cleanly (RAM-only)"),
		"",
		hi.Render("  [Markdown Document Mode (--doc or M)]"),
		norm.Render("    Wheel / PgUpDn / Ctrl+U / Ctrl+D   Scroll compiled Markdown document"),
		norm.Render("    { / }  |  V                        Prev/Next heading  |  Rendered/Source"),
		norm.Render("    j / k / Up / Down / Alt+UpDn       Scroll embedded panel lines"),
		norm.Render("    Space / f / d / u                  Exact full-page turn (zero overlap)"),
		norm.Render("    Tab / Click                        Switch focus (Panel <-> Doc)"),
		norm.Render("    t / P / - / + / O / M              Style / Pos / Rows / Open MD / Toggle"),
		"",
		hi.Render("  [Stream Navigation]"),
		norm.Render("    n / p / Right / Left               Next / Prev segment"),
		norm.Render("    [ / ] / 0  |  a                    Width / Reset  |  Auto-scroll"),
		norm.Render("    c / s / / (Ctrl+F)                 Index / Mirrors / Grep content"),
		norm.Render("    b / B  |  m / R / S / ,            Checkpoints / Mask / Reload / Sync / Config"),
		norm.Render("    q / Esc                            Sync and return to inventory"),
	}
	for i := range lines {
		lines[i] = reader.TruncateWidth(lines[i], m.width)
	}
	lines = append(lines, "", dim.Render("  Press ? or Esc to return..."))
	return strings.Join(lines, "\n")
}
