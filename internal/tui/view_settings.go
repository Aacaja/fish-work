package tui

import (
	"fmt"
	"strings"

	"windiag/internal/disguise"
	"windiag/internal/reader"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type settingRow struct {
	Name  string
	Value string
	Apply func(delta int)
}

func (m *AppModel) settingsRows() []settingRow {
	widthVal := "Auto"
	if m.cfg.ContentWidth > 0 {
		widthVal = fmt.Sprintf("%d cols", m.cfg.ContentWidth)
	}
	compactVal := "Full Height"
	if m.cfg.CompactLines > 0 {
		compactVal = fmt.Sprintf("Bottom %d rows", m.cfg.CompactLines)
	}
	idleVal := "Off"
	if m.cfg.AutoDisguiseIdleSec > 0 {
		idleVal = fmt.Sprintf("%ds idle -> standby", m.cfg.AutoDisguiseIdleSec)
	}
	autoScrollVal := "Off"
	if m.cfg.AutoScrollSec > 0 {
		autoScrollVal = fmt.Sprintf("1 line / %ds", m.cfg.AutoScrollSec)
	}

	return []settingRow{
		{
			Name:  "Markdown Panel Mode",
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
			Name:  "Panel Frame Style",
			Value: DocBoxStyleLabel(m.cfg.DocBoxStyle),
			Apply: func(int) {
				m.cfg.DocBoxStyle = nextStringCycle(allDocBoxStyles, m.cfg.DocBoxStyle)
			},
		},
		{
			Name:  "Panel Position",
			Value: DocBoxPosLabel(m.cfg.DocBoxPos),
			Apply: func(int) {
				m.cfg.DocBoxPos = nextStringCycle(allDocBoxPos, m.cfg.DocBoxPos)
			},
		},
		{
			Name:  "Panel Height",
			Value: fmt.Sprintf("%d rows", m.cfg.DocBoxLines),
			Apply: func(d int) {
				steps := []int{3, 4, 5, 6, 8, 10, 12}
				m.cfg.DocBoxLines = stepCycle(steps, m.cfg.DocBoxLines, d)
				m.clampScroll()
			},
		},
		{
			Name:  "CLI Stream Style",
			Value: disguise.ThemeLabel(disguise.ThemeID(m.cfg.DisguiseTheme)),
			Apply: func(int) {
				m.cfg.DisguiseTheme = string(disguise.NextTheme(m.cfg.DisguiseTheme))
				if m.rawChapterText != "" {
					m.relayoutKeepingPos()
				}
			},
		},
		{
			Name:  "Default Standby Screen",
			Value: disguise.BossSceneLabel(disguise.BossSceneID(m.cfg.BossScene)),
			Apply: func(int) {
				m.cfg.BossScene = string(disguise.NextBossScene(m.cfg.BossScene))
				m.boss.Scene = disguise.BossSceneID(m.cfg.BossScene)
			},
		},
		{
			Name:  "Auto Standby on Focus Lost",
			Value: onOff(m.cfg.AutoDisguiseBlur),
			Apply: func(int) { m.cfg.AutoDisguiseBlur = !m.cfg.AutoDisguiseBlur },
		},
		{
			Name:  "Idle Standby Timeout",
			Value: idleVal,
			Apply: func(d int) {
				steps := []int{0, 15, 30, 60, 120, 300}
				m.cfg.AutoDisguiseIdleSec = stepCycle(steps, m.cfg.AutoDisguiseIdleSec, d)
			},
		},
		{
			Name:  "Mask Item Labels",
			Value: onOff(m.cfg.MaskBookTitles),
			Apply: func(int) { m.cfg.MaskBookTitles = !m.cfg.MaskBookTitles },
		},
		{
			Name:  "Scroll Step (j/k/Wheel)",
			Value: fmt.Sprintf("%d rows", m.cfg.ScrollStep),
			Apply: func(d int) {
				steps := []int{1, 2, 3, 5, 8}
				m.cfg.ScrollStep = stepCycle(steps, m.cfg.ScrollStep, d)
			},
		},
		{
			Name:  "Content Width",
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
			Name:  "Compact Height (CLI Mode)",
			Value: compactVal,
			Apply: func(d int) {
				steps := []int{0, 4, 6, 8, 12, 16}
				m.cfg.CompactLines = stepCycle(steps, m.cfg.CompactLines, d)
				m.clampScroll()
			},
		},
		{
			Name:  "Auto-Scroll Interval (a)",
			Value: autoScrollVal,
			Apply: func(d int) {
				steps := []int{0, 2, 3, 4, 6, 10}
				m.cfg.AutoScrollSec = stepCycle(steps, m.cfg.AutoScrollSec, d)
			},
		},
		{
			Name:  "Apply Remote Text Filters",
			Value: onOff(m.cfg.ApplyReplaceRules),
			Apply: func(int) { m.cfg.ApplyReplaceRules = !m.cfg.ApplyReplaceRules },
		},
		{
			Name:  "Legacy CMD 16-Color Mode",
			Value: onOff(m.cfg.LowColorMode),
			Apply: func(int) { m.cfg.LowColorMode = !m.cfg.LowColorMode },
		},
	}
}

func onOff(v bool) string {
	if v {
		return "ON"
	}
	return "OFF"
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
		m.setStatus("applied (RAM)", false)
	case "left", "h":
		rows[m.settingsCursor].Apply(-1)
		m.setStatus("applied (RAM)", false)
	case "q", "esc":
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
	out = append(out, dim.Render(reader.TruncateWidth("SYSTEM CONFIG // WinDiag Preferences (RAM-only, zero disk writes)", m.width)))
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
	out = append(out, dim.Render(reader.TruncateWidth(fmt.Sprintf("  Standby Key: %s  |  Resume: %s or double %s  |  Exit: Ctrl+X",
		m.cfg.BossKey, m.cfg.RestoreKey, m.cfg.BossKey), m.width)))

	for len(out) < m.height-2 {
		out = append(out, "")
	}
	out = append(out, disguise.RenderDivider(m.width, m.cfg.LowColorMode))
	out = append(out, dim.Render(reader.TruncateWidth("[Enter/←/→]Change  [Esc]Back  [`]Standby", m.width)))
	return strings.Join(out, "\n")
}
