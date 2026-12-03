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

func (m *AppModel) readerContentBox() (boxWidth int, bodyLines int) {
	if m.cfg.DocMode {
		return m.docNovelBoxWidth(), m.docNovelBoxLines()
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
			m.setStatus("doc-embed:ON", false)
		} else {
			disguise.SetWindowTitle(m.cfg.WindowTitle)
			m.setStatus("doc-embed:OFF", false)
		}
		_ = m.cfg.Save(m.dataDir)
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
			_ = m.cfg.Save(m.dataDir)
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
			_ = m.cfg.Save(m.dataDir)
			m.setStatus("box:"+m.cfg.DocBoxStyle, false)
			return m, nil
		}
		next := disguise.NextTheme(m.cfg.DisguiseTheme)
		m.cfg.DisguiseTheme = string(next)
		_ = m.cfg.Save(m.dataDir)
		if m.rawChapterText != "" {
			m.relayoutKeepingPos()
		}
		m.setStatus("theme:"+string(next), false)
	case "m":
		m.cfg.MaskBookTitles = !m.cfg.MaskBookTitles
		_ = m.cfg.Save(m.dataDir)
	case "[":
		w, _ := m.readerContentBox()
		w -= 6
		if w < 30 {
			w = 30
		}
		m.cfg.ContentWidth = w
		_ = m.cfg.Save(m.dataDir)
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
		_ = m.cfg.Save(m.dataDir)
		if m.rawChapterText != "" {
			m.relayoutKeepingPos()
		}
		m.setStatus("width adjusted", false)
	case "-":
		if m.cfg.DocMode {
			m.cfg.DocBoxLines = max(3, m.cfg.DocBoxLines-1)
			_ = m.cfg.Save(m.dataDir)
			m.clampScroll()
			m.setStatus(fmt.Sprintf("box:%d rows", m.cfg.DocBoxLines), false)
			return m, nil
		}
		_, curH := m.readerContentBox()
		nh := curH - 2
		if nh < 3 {
			nh = 3
		}
		m.cfg.CompactLines = nh
		_ = m.cfg.Save(m.dataDir)
		m.clampScroll()
		m.setStatus(fmt.Sprintf("rows:%d", nh), false)
	case "+", "=":
		if m.cfg.DocMode {
			m.cfg.DocBoxLines = min(max(m.height-8, 3), m.cfg.DocBoxLines+1)
			_ = m.cfg.Save(m.dataDir)
			m.clampScroll()
			m.setStatus(fmt.Sprintf("box:%d rows", m.cfg.DocBoxLines), false)
			return m, nil
		}
		if m.cfg.CompactLines > 0 {
			m.cfg.CompactLines += 2
			if m.cfg.CompactLines >= m.height-2 {
				m.cfg.CompactLines = 0
			}
			_ = m.cfg.Save(m.dataDir)
			m.clampScroll()
		}
	case "0":
		m.cfg.ContentWidth = 0
		m.cfg.CompactLines = 0
		if m.cfg.DocMode {
			m.cfg.DocBoxLines = 5
		}
		_ = m.cfg.Save(m.dataDir)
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
	if m.demoMode {
		m.setStatus("bm saved (demo)", false)
		return nil
	}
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
		return bookActionMsg{message: "bookmark saved", err: err}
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
	// In compact corner mode, push content to the bottom of the terminal so top looks empty/calm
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
		hi.Render("  快捷键速查（按 ? / Esc / q 关闭帮助）"),
		disguise.RenderDivider(m.width, m.cfg.LowColorMode),
		hi.Render("  [全局伪装与应急]"),
		norm.Render("    ` (反引号)       一键瞬切老板屏（MD 模式下直接隐藏小说框，仅留真实 MD 且可继续翻页）"),
		norm.Render("    Ctrl+R / 双击 `  从老板屏恢复阅读（老板屏下 Tab 可在纯 MD / 假命令行间切换）"),
		norm.Render("    Ctrl+X / Ctrl+C  立即同步进度并清屏无痕退出回真实命令行"),
		norm.Render("    窗口失焦 / 闲置  自动触发老板伪装（可在设置中开关或调秒数）"),
		"",
		hi.Render("  [MD 文档内嵌小说框模式 (--doc README.md 或阅读页按 M 开启)]"),
		norm.Render("    鼠标滚轮 / PgUp / PgDn / Ctrl+U / Ctrl+D  全局上下翻页编译后的 MD 项目文档"),
		norm.Render("    { / } 与 V                                上/下章节标题跳转  |  切换编译视图 <-> 源码视图"),
		norm.Render("    j / k / ↑ / ↓ / Alt+↑↓ / Space            独立微滚/翻页内嵌小说文本框"),
		norm.Render("    Tab                                       切换方向键焦点（小说框 <-> MD 文档）"),
		norm.Render("    t / P / - / + / O / M                     换框样式(quote/code/box) / 换位置 / 调行数 / 选 MD 文件 / 开关模式"),
		"",
		hi.Render("  [阅读页面通用]"),
		norm.Render("    n / p 或 → / ←        下一章 / 上一章"),
		norm.Render("    [ / ]  与  0          调窄列宽 / 重置布局"),
		norm.Render("    a                     开关免手定时自动微滚"),
		norm.Render("    c / s / /             目录跳转 / 在线换源 / 书内全文搜索"),
		norm.Render("    b / B                 查看云端书签 / 添加当前位置书签"),
		norm.Render("    m / R / S / ,         书名脱敏开关 / 强制刷新本章 / 立即同步云端 / 设置"),
		norm.Render("    q / Esc               同步进度并返回书架"),
		"",
		hi.Render("  [书架页面]"),
		norm.Render("    Enter 打开  |  / 全网并发搜书  |  Tab 切换分组  |  f 书架过滤  |  r 刷新  |  L 切账号"),
	}
	for i := range lines {
		lines[i] = reader.TruncateWidth(lines[i], m.width)
	}
	lines = append(lines, "", dim.Render("  Press ? or Esc to return..."))
	return strings.Join(lines, "\n")
}
