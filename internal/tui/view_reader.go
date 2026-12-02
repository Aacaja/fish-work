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
	theme := disguise.ThemeID(m.cfg.DisguiseTheme)
	prefixW := disguise.PrefixWidth(theme, boxW)
	textW := boxW - prefixW - 1
	if textW < 16 {
		textW = 16
	}
	indent := theme == disguise.ThemeManPage || theme == disguise.ThemeOfficeCMD
	m.wrappedLines, m.totalRunes = reader.LayoutChapter(m.rawChapterText, textW, indent)
	m.lineOffset = reader.LineForRuneOffset(m.wrappedLines, targetRune)
	m.clampScroll()
}

func (m *AppModel) clampScroll() {
	_, bodyH := m.readerContentBox()
	maxOff := len(m.wrappedLines) - bodyH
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

func (m *AppModel) scrollDown(lines int) tea.Cmd {
	if len(m.wrappedLines) == 0 {
		return nil
	}
	_, bodyH := m.readerContentBox()
	maxOff := len(m.wrappedLines) - bodyH
	if maxOff < 0 {
		maxOff = 0
	}
	if m.lineOffset >= maxOff {
		// Reached bottom of chapter -> advance to next chapter automatically
		return m.gotoChapter(m.chapterIndex+1, 0)
	}
	m.lineOffset += lines
	if m.lineOffset > maxOff {
		m.lineOffset = maxOff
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
	pageStep := max(bodyH-1, 1)

	switch k {
	case "j", "down":
		return m, m.scrollDown(m.cfg.ScrollStep)
	case "k", "up":
		return m, m.scrollUp(m.cfg.ScrollStep)
	case " ", "pgdown", "f", "d":
		return m, m.scrollDown(pageStep)
	case "pgup", "u":
		return m, m.scrollUp(pageStep)
	case "n", "right", "l":
		return m, m.gotoChapter(m.chapterIndex+1, 0)
	case "p", "left", "h":
		return m, m.gotoChapter(m.chapterIndex-1, 0)
	case "g":
		m.lineOffset = 0
		m.recordLocalProgress(true)
	case "G":
		m.lineOffset = max(0, len(m.wrappedLines)-bodyH)
		m.recordLocalProgress(true)
	case "t":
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
		_ = m.cfg.Save(m.dataDir)
		if m.rawChapterText != "" {
			m.relayoutKeepingPos()
		}
		m.setStatus("full view", false)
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
	case "/":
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
		norm.Render("    ` (反引号)       一键瞬切老板伪装屏（任意页面均生效）"),
		norm.Render("    Ctrl+R / 双击 `  从老板屏恢复阅读（老板屏下 Tab 切假场景，Enter 假执行命令）"),
		norm.Render("    Ctrl+X / Ctrl+C  立即同步进度并清屏无痕退出回真实命令行"),
		norm.Render("    窗口失焦 / 闲置  自动切换老板屏（可在设置中开关或调秒数）"),
		"",
		hi.Render("  [阅读页面]"),
		norm.Render("    j / k / ↑ / ↓ / 滚轮  温和微滚（默认每次 3 行，防余光注意）"),
		norm.Render("    Space / PgDn / PgUp   整页翻页（到底自动切换下一章）"),
		norm.Render("    n / p 或 → / ←        下一章 / 上一章"),
		norm.Render("    t                     实时循环切换 5 套工作伪装皮肤"),
		norm.Render("    [ / ]  与  - / + / 0  调窄列宽 / 底部微窗行数 / 恢复全屏"),
		norm.Render("    a                     开关免手定时自动微滚"),
		norm.Render("    c / s / /             目录跳转 / 在线换源 / 书内全文搜索"),
		norm.Render("    b / B                 查看云端书签 / 添加当前位置书签"),
		norm.Render("    m / R / S / ,         书名脱敏开关 / 强制刷新本章 / 立即同步云端 / 设置"),
		norm.Render("    q / Esc               同步进度并返回书架"),
		"",
		hi.Render("  [书架页面]"),
		norm.Render("    Enter 打开  |  / 全网并发搜书  |  Tab 切换分组  |  f 书架过滤"),
		norm.Render("    r 强制刷新书架  |  C 服务端缓存  |  d 移出书架  |  L 切换账号"),
	}
	for i := range lines {
		lines[i] = reader.TruncateWidth(lines[i], m.width)
	}
	lines = append(lines, "", dim.Render("  Press ? or Esc to return..."))
	return strings.Join(lines, "\n")
}
