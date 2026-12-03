package tui

import (
	"fmt"
	"strings"

	"github.com/Aacaja/fish-work/internal/disguise"
	"github.com/Aacaja/fish-work/internal/reader"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type settingRow struct {
	Name  string
	Value string
	Apply func(delta int)
}

func (m *AppModel) settingsRows() []settingRow {
	widthVal := "自适应全宽"
	if m.cfg.ContentWidth > 0 {
		widthVal = fmt.Sprintf("%d 列", m.cfg.ContentWidth)
	}
	compactVal := "全高"
	if m.cfg.CompactLines > 0 {
		compactVal = fmt.Sprintf("底部微窗 %d 行", m.cfg.CompactLines)
	}
	idleVal := "关闭"
	if m.cfg.AutoDisguiseIdleSec > 0 {
		idleVal = fmt.Sprintf("%d 秒无操作自动切老板屏", m.cfg.AutoDisguiseIdleSec)
	}
	autoScrollVal := "关闭"
	if m.cfg.AutoScrollSec > 0 {
		autoScrollVal = fmt.Sprintf("每 %d 秒滚动 1 行", m.cfg.AutoScrollSec)
	}

	return []settingRow{
		{
			Name:  "MD 文档内嵌文本框模式",
			Value: onOff(m.cfg.DocMode),
			Apply: func(int) {
				m.cfg.DocMode = !m.cfg.DocMode
				if m.cfg.DocMode {
					m.ensureFallbackDoc()
				}
				if m.rawChapterText != "" {
					m.relayoutKeepingPos()
				}
			},
		},
		{
			Name:  "MD 内嵌文本框伪装样式",
			Value: DocBoxStyleLabel(m.cfg.DocBoxStyle),
			Apply: func(int) {
				m.cfg.DocBoxStyle = nextStringCycle(allDocBoxStyles, m.cfg.DocBoxStyle)
			},
		},
		{
			Name:  "MD 内嵌文本框位置",
			Value: DocBoxPosLabel(m.cfg.DocBoxPos),
			Apply: func(int) {
				m.cfg.DocBoxPos = nextStringCycle(allDocBoxPos, m.cfg.DocBoxPos)
			},
		},
		{
			Name:  "MD 内嵌文本框高度",
			Value: fmt.Sprintf("%d 行", m.cfg.DocBoxLines),
			Apply: func(d int) {
				steps := []int{3, 4, 5, 6, 8, 10, 12}
				m.cfg.DocBoxLines = stepCycle(steps, m.cfg.DocBoxLines, d)
				m.clampScroll()
			},
		},
		{
			Name:  "阅读伪装皮肤 (命令行模式)",
			Value: disguise.ThemeLabel(disguise.ThemeID(m.cfg.DisguiseTheme)),
			Apply: func(int) {
				m.cfg.DisguiseTheme = string(disguise.NextTheme(m.cfg.DisguiseTheme))
				if m.rawChapterText != "" {
					m.relayoutKeepingPos()
				}
			},
		},
		{
			Name:  "默认老板键场景",
			Value: disguise.BossSceneLabel(disguise.BossSceneID(m.cfg.BossScene)),
			Apply: func(int) {
				m.cfg.BossScene = string(disguise.NextBossScene(m.cfg.BossScene))
				m.boss.Scene = disguise.BossSceneID(m.cfg.BossScene)
			},
		},
		{
			Name:  "窗口失焦自动伪装 (Focus Out)",
			Value: onOff(m.cfg.AutoDisguiseBlur),
			Apply: func(int) { m.cfg.AutoDisguiseBlur = !m.cfg.AutoDisguiseBlur },
		},
		{
			Name:  "闲置自动伪装超时",
			Value: idleVal,
			Apply: func(d int) {
				steps := []int{0, 15, 30, 60, 120, 300}
				m.cfg.AutoDisguiseIdleSec = stepCycle(steps, m.cfg.AutoDisguiseIdleSec, d)
			},
		},
		{
			Name:  "书名与章节脱敏代号",
			Value: onOff(m.cfg.MaskBookTitles),
			Apply: func(int) { m.cfg.MaskBookTitles = !m.cfg.MaskBookTitles },
		},
		{
			Name:  "每次微滚行数 (j/k/滚轮)",
			Value: fmt.Sprintf("%d 行", m.cfg.ScrollStep),
			Apply: func(d int) {
				steps := []int{1, 2, 3, 5, 8}
				m.cfg.ScrollStep = stepCycle(steps, m.cfg.ScrollStep, d)
			},
		},
		{
			Name:  "正文显示宽度",
			Value: widthVal,
			Apply: func(d int) {
				steps := []int{0, 40, 52, 64, 80, 96}
				m.cfg.ContentWidth = stepCycle(steps, m.cfg.ContentWidth, d)
				if m.rawChapterText != "" {
					m.relayoutKeepingPos()
				}
			},
		},
		{
			Name:  "底部微窗高度 (Compact)",
			Value: compactVal,
			Apply: func(d int) {
				steps := []int{0, 4, 6, 8, 12, 16}
				m.cfg.CompactLines = stepCycle(steps, m.cfg.CompactLines, d)
				m.clampScroll()
			},
		},
		{
			Name:  "自动微滚速度 (按 a 启停)",
			Value: autoScrollVal,
			Apply: func(d int) {
				steps := []int{0, 2, 3, 4, 6, 10}
				m.cfg.AutoScrollSec = stepCycle(steps, m.cfg.AutoScrollSec, d)
			},
		},
		{
			Name:  "应用服务端替换净化规则",
			Value: onOff(m.cfg.ApplyReplaceRules),
			Apply: func(int) { m.cfg.ApplyReplaceRules = !m.cfg.ApplyReplaceRules },
		},
		{
			Name:  "经典 CMD 16色兼容模式",
			Value: onOff(m.cfg.LowColorMode),
			Apply: func(int) { m.cfg.LowColorMode = !m.cfg.LowColorMode },
		},
	}
}

func onOff(v bool) string {
	if v {
		return "开启"
	}
	return "关闭"
}

func stepCycle(steps []int, cur, delta int) int {
	idx := 0
	for i, s := range steps {
		if s == cur {
			idx = i
			break
		}
	}
	if delta < 0 {
		return steps[(idx-1+len(steps))%len(steps)]
	}
	return steps[(idx+1)%len(steps)]
}

func (m *AppModel) updateSettings(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	rows := m.settingsRows()
	switch msg.String() {
	case "j", "down":
		m.settingsCursor = (m.settingsCursor + 1) % len(rows)
	case "k", "up":
		m.settingsCursor = (m.settingsCursor - 1 + len(rows)) % len(rows)
	case "enter", " ", "right", "l":
		rows[m.settingsCursor].Apply(1)
		_ = m.cfg.Save(m.dataDir)
		m.setStatus("saved", false)
	case "left", "h":
		rows[m.settingsCursor].Apply(-1)
		_ = m.cfg.Save(m.dataDir)
		m.setStatus("saved", false)
	case "q", "esc":
		_ = m.cfg.Save(m.dataDir)
		m.view = m.prevView
	}
	return m, nil
}

func (m *AppModel) viewSettings() string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	norm := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	sel := lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Background(lipgloss.Color("236"))
	if m.cfg.LowColorMode {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		norm = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		sel = lipgloss.NewStyle().Reverse(true)
	}

	rows := m.settingsRows()
	var out []string
	out = append(out, dim.Render(reader.TruncateWidth("SYSTEM CONFIG // WinDiag Preferences (auto-saved)", m.width)))
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))

	for i, r := range rows {
		mark := "  "
		if i == m.settingsCursor {
			mark = "> "
		}
		line := fmt.Sprintf("%s%s : %s", mark, reader.PadWidth(r.Name, 30), r.Value)
		line = reader.TruncateWidth(line, m.width)
		if i == m.settingsCursor {
			out = append(out, sel.Render(reader.PadWidth(line, m.width)))
		} else {
			out = append(out, norm.Render(line))
		}
	}

	out = append(out, "")
	out = append(out, dim.Render(reader.TruncateWidth(fmt.Sprintf("  Boss Key: %s  |  Restore: %s or double %s  |  Panic Exit: Ctrl+X",
		m.cfg.BossKey, m.cfg.RestoreKey, m.cfg.BossKey), m.width)))
	out = append(out, dim.Render(reader.TruncateWidth(fmt.Sprintf("  Server: %s%s  |  DataDir: %s",
		m.cfg.ServerURL, m.cfg.APIPrefix, m.dataDir), m.width)))

	for len(out) < m.height-2 {
		out = append(out, "")
	}
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))
	out = append(out, dim.Render(reader.TruncateWidth("[Enter/←/→]Change  [Esc]Back  [`]Boss", m.width)))
	return strings.Join(out, "\n")
}
