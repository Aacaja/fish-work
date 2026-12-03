package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Aacaja/fish-work/internal/disguise"
	"github.com/Aacaja/fish-work/internal/markdown"
	"github.com/Aacaja/fish-work/internal/reader"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	allDocBoxStyles = []string{"quote", "code", "box"}
	allDocBoxPos    = []string{"bottom", "middle", "inline"}
)

func nextStringCycle(list []string, cur string) string {
	for i, v := range list {
		if v == cur {
			return list[(i+1)%len(list)]
		}
	}
	return list[0]
}

// DocBoxStyleLabel returns a readable Chinese label for settings.
func DocBoxStyleLabel(style string) string {
	switch style {
	case "code":
		return "code (MD 代码/日志块伪装)"
	case "box":
		return "box (MD 紧凑注记边框)"
	default:
		return "quote (MD 引用注释块 > Note - 默认)"
	}
}

// DocBoxPosLabel returns a readable Chinese label for settings.
func DocBoxPosLabel(pos string) string {
	switch pos {
	case "middle":
		return "middle (悬浮于 MD 正文中央)"
	case "inline":
		return "inline (内联嵌入 MD 段落流中)"
	default:
		return "bottom (固定于 MD 视口底部 - 默认)"
	}
}

// LoadDocTarget loads a single .md file or discovers all .md files inside a directory.
func (m *AppModel) LoadDocTarget(target string) error {
	target = strings.TrimSpace(target)
	if target == "" {
		m.ensureFallbackDoc()
		return nil
	}
	files, err := markdown.DiscoverMarkdownFiles(target)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no markdown files found in %s", target)
	}
	m.docFiles = files
	m.docFileIdx = 0
	return m.openDocIndex(0)
}

func (m *AppModel) openDocIndex(idx int) error {
	if idx < 0 || idx >= len(m.docFiles) {
		return fmt.Errorf("doc index out of range")
	}
	doc, err := markdown.LoadFile(m.docFiles[idx])
	if err != nil {
		return err
	}
	m.docFileIdx = idx
	m.doc = doc
	m.docScroll = 0
	m.doc.Render(max(m.width-2, 24), m.cfg.LowColorMode, m.docRawMode)
	disguise.SetWindowTitle(fmt.Sprintf("%s - Markdown Viewer", doc.Title))
	return nil
}

func (m *AppModel) ensureFallbackDoc() {
	if m.doc != nil {
		return
	}
	m.doc = markdown.BuiltinFallbackDoc()
	m.doc.Render(max(m.width-2, 24), m.cfg.LowColorMode, m.docRawMode)
}

func (m *AppModel) scrollDoc(delta int) {
	m.ensureFallbackDoc()
	m.doc.Render(max(m.width-2, 24), m.cfg.LowColorMode, m.docRawMode)
	maxOff := max(0, len(m.doc.Lines)-max(m.height-4, 3))
	m.docScroll += delta
	if m.docScroll < 0 {
		m.docScroll = 0
	}
	if m.docScroll > maxOff {
		m.docScroll = maxOff
	}
}

// docNovelBoxWidth returns the inner text width for the embedded novel box inside MD mode.
func (m *AppModel) docNovelBoxWidth() int {
	w := m.width - 6
	if m.cfg.ContentWidth > 0 && m.cfg.ContentWidth < w {
		w = m.cfg.ContentWidth
	}
	if w < 24 {
		w = max(m.width-4, 20)
	}
	return w
}

func (m *AppModel) docNovelBoxLines() int {
	n := m.cfg.DocBoxLines
	if n < 3 {
		n = 3
	}
	maxAllowed := max(m.height-8, 3)
	if n > maxAllowed {
		n = maxAllowed
	}
	return n
}

// renderEmbeddedNovelBox renders the disguised controllable novel text box blended into Markdown.
func (m *AppModel) renderEmbeddedNovelBox() []string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	norm := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	codeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("248"))
	if m.cfg.LowColorMode {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		norm = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		codeStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
	}

	boxInnerW := m.docNovelBoxWidth()
	bodyRows := m.docNovelBoxLines()
	displayTitle := disguise.MaskTitle(m.currentBook.BookURL, m.currentBook.Name, m.cfg.MaskBookTitles, m.cfg.BookAliases)

	pct := 0
	if len(m.wrappedLines) > 1 {
		pct = (m.lineOffset * 100) / (len(m.wrappedLines) - 1)
		if pct > 100 {
			pct = 100
		}
	}
	totalChap := max(len(m.chapters), int(m.currentBook.TotalChapterNum))
	if totalChap <= 0 {
		totalChap = m.chapterIndex + 1
	}

	focusTag := "text"
	if m.docFocusMD {
		focusTag = "doc"
	}
	autoTag := ""
	if m.autoScrollOn {
		autoTag = " auto"
	}
	metaTag := fmt.Sprintf("%s | %d/%d (%d%%) | %s | %s%s",
		displayTitle, m.chapterIndex+1, totalChap, pct, m.syncState, focusTag, autoTag)

	// Extract visible lines of the chapter
	contentRows := make([]string, bodyRows)
	if m.chapterLoading {
		contentRows[0] = "[loading segment...]"
	} else {
		for r := 0; r < bodyRows; r++ {
			idx := m.lineOffset + r
			if idx >= 0 && idx < len(m.wrappedLines) {
				contentRows[r] = reader.TruncateWidth(m.wrappedLines[idx].Text, boxInnerW)
			}
		}
	}

	var out []string
	switch m.cfg.DocBoxStyle {
	case "code":
		top := reader.TruncateWidth("```text  # "+metaTag, m.width)
		out = append(out, dim.Render(top))
		for _, ln := range contentRows {
			out = append(out, codeStyle.Render("  "+ln))
		}
		out = append(out, dim.Render("```"))

	case "box":
		frameW := min(boxInnerW+4, m.width)
		inner := max(frameW-4, 16)
		hdr := reader.TruncateWidth(" [Note: "+metaTag+"] ", inner)
		dashLen := max(inner-len([]rune(hdr)), 0)
		// Compute display width cleanly for border alignment
		hdrText := "┌─" + hdr
		if pad := frameW - 1 - lipgloss.Width(hdrText); pad > 0 {
			hdrText += strings.Repeat("─", pad)
		}
		hdrText += "┐"
		_ = dashLen
		out = append(out, dim.Render(reader.TruncateWidth(hdrText, m.width)))
		for _, ln := range contentRows {
			row := "│ " + reader.PadWidth(ln, inner) + " │"
			out = append(out, dim.Render("│ ")+norm.Render(reader.PadWidth(ln, inner))+dim.Render(" │"))
			_ = row
		}
		bot := "└" + strings.Repeat("─", max(frameW-2, 2)) + "┘"
		out = append(out, dim.Render(reader.TruncateWidth(bot, m.width)))

	default: // "quote" (default — blends naturally as a Markdown > Note blockquote)
		hdr := reader.TruncateWidth("│ > Note ("+metaTag+")", m.width)
		out = append(out, dim.Render(hdr))
		for _, ln := range contentRows {
			out = append(out, dim.Render("│   ")+norm.Render(ln))
		}
	}
	return out
}

// renderPureDocBoss renders ONLY the real Markdown document with the novel box completely vanished.
func (m *AppModel) renderPureDocBoss() string {
	m.ensureFallbackDoc()
	m.doc.Render(max(m.width-2, 24), m.cfg.LowColorMode, m.docRawMode)

	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	if m.cfg.LowColorMode {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	}

	var out []string
	out = append(out, dim.Render(reader.TruncateWidth(m.doc.SummaryHeader(m.docScroll, len(m.doc.Lines)), m.width)))
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))

	bodyH := max(m.height-3, 3)
	for r := 0; r < bodyH; r++ {
		idx := m.docScroll + r
		if idx >= 0 && idx < len(m.doc.Lines) {
			out = append(out, markdown.RenderLine(m.doc.Lines[idx], m.width))
		} else {
			out = append(out, "")
		}
	}

	footer := fmt.Sprintf("READ-ONLY | %s | Lines %d-%d of %d | [V]Render/Src [{/}]Heading",
		m.doc.Path, m.docScroll+1, min(m.docScroll+bodyH, len(m.doc.Lines)), len(m.doc.Lines))
	out = append(out, dim.Render(reader.TruncateWidth(footer, m.width)))
	return strings.Join(out, "\n")
}

// viewReaderDocMode renders the real Markdown document with the controllable embedded novel box.
func (m *AppModel) viewReaderDocMode() string {
	m.ensureFallbackDoc()
	m.doc.Render(max(m.width-2, 24), m.cfg.LowColorMode, m.docRawMode)

	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	if m.cfg.LowColorMode {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	}

	boxLines := m.renderEmbeddedNovelBox()
	boxH := len(boxLines)

	var out []string
	out = append(out, dim.Render(reader.TruncateWidth(m.doc.SummaryHeader(m.docScroll, len(m.doc.Lines)), m.width)))
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))

	availH := max(m.height-3, boxH+2)

	switch m.cfg.DocBoxPos {
	case "inline":
		// Merge the novel box directly into the Markdown document flow at m.doc.InlineAt!
		insertAt := m.doc.InlineAt
		if insertAt < 0 {
			insertAt = 0
		}
		if insertAt > len(m.doc.Lines) {
			insertAt = len(m.doc.Lines)
		}
		totalVirtual := len(m.doc.Lines) + boxH
		for r := 0; r < availH; r++ {
			vIdx := m.docScroll + r
			if vIdx < 0 || vIdx >= totalVirtual {
				out = append(out, "")
				continue
			}
			if vIdx < insertAt {
				out = append(out, markdown.RenderLine(m.doc.Lines[vIdx], m.width))
			} else if vIdx < insertAt+boxH {
				out = append(out, boxLines[vIdx-insertAt])
			} else {
				docIdx := vIdx - boxH
				out = append(out, markdown.RenderLine(m.doc.Lines[docIdx], m.width))
			}
		}

	case "middle":
		// Split real Markdown above & below the anchored embedded box
		docRows := max(availH-boxH-2, 2)
		topRows := docRows / 2
		botRows := docRows - topRows

		for r := 0; r < topRows; r++ {
			idx := m.docScroll + r
			if idx >= 0 && idx < len(m.doc.Lines) {
				out = append(out, markdown.RenderLine(m.doc.Lines[idx], m.width))
			} else {
				out = append(out, "")
			}
		}
		out = append(out, "")
		out = append(out, boxLines...)
		out = append(out, "")
		for r := 0; r < botRows; r++ {
			idx := m.docScroll + topRows + r
			if idx >= 0 && idx < len(m.doc.Lines) {
				out = append(out, markdown.RenderLine(m.doc.Lines[idx], m.width))
			} else {
				out = append(out, "")
			}
		}

	default: // "bottom" — real MD occupies top ~75%, controllable novel box anchored cleanly at bottom
		docRows := max(availH-boxH-1, 2)
		for r := 0; r < docRows; r++ {
			idx := m.docScroll + r
			if idx >= 0 && idx < len(m.doc.Lines) {
				out = append(out, markdown.RenderLine(m.doc.Lines[idx], m.width))
			} else {
				out = append(out, "")
			}
		}
		out = append(out, "")
		out = append(out, boxLines...)
	}

	focusName := "BOX"
	if m.docFocusMD {
		focusName = "DOC"
	}
	footer := fmt.Sprintf("MD:%s | Focus:%s[Tab] | V:Render/Src | {/}:Heading | t:BoxStyle P:Pos O:File ` :Hide",
		m.doc.Title, focusName)
	if m.statusMsg != "" {
		footer = m.statusMsg + " | " + footer
	}
	out = append(out, dim.Render(reader.TruncateWidth(footer, m.width)))
	return strings.Join(out, "\n")
}

// docBoxYRange returns the [startY, endY) terminal row span occupied by the embedded novel box.
func (m *AppModel) docBoxYRange() (int, int) {
	boxH := m.docNovelBoxLines() + 1
	if m.cfg.DocBoxStyle == "code" || m.cfg.DocBoxStyle == "box" {
		boxH = m.docNovelBoxLines() + 2
	}
	availH := max(m.height-3, boxH+2)
	const headerOffset = 2 // header + divider

	switch m.cfg.DocBoxPos {
	case "inline":
		if m.doc == nil {
			return -1, -1
		}
		start := headerOffset + (m.doc.InlineAt - m.docScroll)
		return start, start + boxH
	case "middle":
		docRows := max(availH-boxH-2, 2)
		topRows := docRows / 2
		start := headerOffset + topRows + 1
		return start, start + boxH
	default: // "bottom"
		docRows := max(availH-boxH-1, 2)
		start := headerOffset + docRows + 1
		return start, start + boxH
	}
}

// --- Markdown File Picker / Path Loader View ---

func (m *AppModel) updateDocPicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.docPathTyping {
		switch k {
		case "enter":
			m.docPathTyping = false
			m.docPathInput.Blur()
			target := strings.TrimSpace(m.docPathInput.Value())
			if target != "" {
				if err := m.LoadDocTarget(target); err != nil {
					m.setStatus("open err: "+err.Error(), true)
				} else {
					m.cfg.DocPath = target
					m.cfg.DocMode = true
					_ = m.cfg.Save(m.dataDir)
					m.setStatus("opened "+m.doc.Title, false)
					m.view = m.prevView
					if m.rawChapterText != "" {
						m.relayoutKeepingPos()
					}
				}
			}
			return m, nil
		case "esc":
			m.docPathTyping = false
			m.docPathInput.Blur()
			return m, nil
		default:
			var cmd tea.Cmd
			m.docPathInput, cmd = m.docPathInput.Update(msg)
			return m, cmd
		}
	}

	switch k {
	case "j", "down":
		if len(m.docFiles) > 0 && m.docPickerCursor < len(m.docFiles)-1 {
			m.docPickerCursor++
		}
	case "k", "up":
		if m.docPickerCursor > 0 {
			m.docPickerCursor--
		}
	case "/", "ctrl+f":
		m.docPathTyping = true
		m.docPathInput.Focus()
	case "enter":
		if len(m.docFiles) > 0 && m.docPickerCursor < len(m.docFiles) {
			if err := m.openDocIndex(m.docPickerCursor); err != nil {
				m.setStatus("open err: "+err.Error(), true)
			} else {
				m.cfg.DocMode = true
				_ = m.cfg.Save(m.dataDir)
				m.view = m.prevView
				if m.rawChapterText != "" {
					m.relayoutKeepingPos()
				}
			}
		} else {
			m.docPathTyping = true
			m.docPathInput.Focus()
		}
	case "q", "esc":
		m.view = m.prevView
	}
	return m, nil
}

func (m *AppModel) viewDocPicker() string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	norm := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	sel := lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Background(lipgloss.Color("236"))
	if m.cfg.LowColorMode {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		norm = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		sel = lipgloss.NewStyle().Reverse(true)
	}

	var out []string
	out = append(out, dim.Render(reader.TruncateWidth(fmt.Sprintf("MARKDOWN WORKSPACE // %d files", len(m.docFiles)), m.width)))
	out = append(out, norm.Render("Path: ")+m.docPathInput.View())
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))

	bodyH := max(m.height-5, 3)
	if len(m.docFiles) == 0 {
		out = append(out, dim.Render("  [INFO] Press / to enter any .md file or project folder path (e.g. .\\README.md or .\\docs)."))
	} else {
		start := 0
		if m.docPickerCursor >= bodyH {
			start = m.docPickerCursor - bodyH + 1
		}
		end := min(len(m.docFiles), start+bodyH)
		for i := start; i < end; i++ {
			f := m.docFiles[i]
			mark := "  "
			if i == m.docFileIdx {
				mark = "* "
			}
			if i == m.docPickerCursor {
				mark = "> "
			}
			line := fmt.Sprintf("%s%-24s  %s", mark, filepath.Base(f), f)
			line = reader.TruncateWidth(line, m.width)
			if i == m.docPickerCursor {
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
	out = append(out, dim.Render(reader.TruncateWidth("[Enter]Open  [/]InputPath  [Esc]Back  [`]Boss", m.width)))
	return strings.Join(out, "\n")
}
