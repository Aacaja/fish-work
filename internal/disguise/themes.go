package disguise

import (
	"fmt"
	"strings"
	"time"

	"windiag/internal/reader"
	"github.com/charmbracelet/lipgloss"
)

// ThemeID identifies a reading disguise skin.
type ThemeID string

const (
	ThemeOfficeCMD   ThemeID = "office-cmd"
	ThemeLogTail     ThemeID = "log-tail"
	ThemeCodeComment ThemeID = "code-comment"
	ThemeBuildOutput ThemeID = "build-output"
	ThemeManPage     ThemeID = "man-page"
)

// AllThemes lists themes in cycle order.
var AllThemes = []ThemeID{
	ThemeOfficeCMD,
	ThemeLogTail,
	ThemeCodeComment,
	ThemeBuildOutput,
	ThemeManPage,
}

// ThemeLabel returns a neutral technical label for settings.
func ThemeLabel(id ThemeID) string {
	switch id {
	case ThemeOfficeCMD:
		return "office-cmd (Windows CLI - default)"
	case ThemeLogTail:
		return "log-tail (Service Log Stream)"
	case ThemeCodeComment:
		return "code-comment (Source Comment View)"
	case ThemeBuildOutput:
		return "build-output (Build Diagnostic Stream)"
	case ThemeManPage:
		return "man-page (Minimal Pager)"
	default:
		return string(id)
	}
}

// NextTheme cycles to the next disguise theme.
func NextTheme(cur string) ThemeID {
	for i, t := range AllThemes {
		if string(t) == cur {
			return AllThemes[(i+1)%len(AllThemes)]
		}
	}
	return ThemeOfficeCMD
}

// RenderMeta carries status info encoded subtly into the disguised header/footer.
type RenderMeta struct {
	DisplayTitle string // masked or real book title
	ChapterTitle string
	ChapterIndex int
	ChapterTotal int
	LineOffset   int
	TotalLines   int
	SyncStatus   string // "OK", "SYNC", "LOCAL", "OFFLINE"
	AutoScroll   bool
	Masked       bool
	CompactMode  bool
	LowColor     bool
	Hint         string
}

// PrefixWidth returns how many display columns the theme's line prefix consumes.
func PrefixWidth(id ThemeID, totalWidth int) int {
	if totalWidth < 46 {
		switch id {
		case ThemeOfficeCMD, ThemeLogTail:
			return 4
		case ThemeCodeComment:
			return 6
		case ThemeBuildOutput:
			return 4
		default:
			return 2
		}
	}
	switch id {
	case ThemeOfficeCMD:
		return 19 // "[14:23:08] [INFO] "
	case ThemeLogTail:
		return 24 // "14:23:08 [DEBUG] [wrk] "
	case ThemeCodeComment:
		return 9 // " 012 | // "
	case ThemeBuildOutput:
		return 11 // "  [check] "
	case ThemeManPage:
		return 2 // "  "
	default:
		return 2
	}
}

// RenderHeader formats the top bar of the reading screen in the chosen disguise style.
func RenderHeader(id ThemeID, width int, meta RenderMeta) string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	if meta.LowColor {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	}

	chapInfo := fmt.Sprintf("seg_%04d", meta.ChapterIndex+1)
	if !meta.Masked && meta.ChapterTitle != "" {
		chapInfo = meta.ChapterTitle
	}

	var raw string
	switch id {
	case ThemeOfficeCMD:
		raw = fmt.Sprintf("Microsoft Windows [Version 10.0.22631.4460] | C:\\Users\\Admin> windiag /scan %s (%s)", meta.DisplayTitle, chapInfo)
	case ThemeLogTail:
		raw = fmt.Sprintf("tail -f /var/log/services/%s.log  # stream=%s", meta.DisplayTitle, chapInfo)
	case ThemeCodeComment:
		raw = fmt.Sprintf("NORMAL  src/modules/%s.go  [utf-8]  %s", meta.DisplayTitle, chapInfo)
	case ThemeBuildOutput:
		raw = fmt.Sprintf("build-watch --target=%s --stage=%s --incremental", meta.DisplayTitle, chapInfo)
	default:
		raw = fmt.Sprintf("MANUAL(1)  %s  --  %s", meta.DisplayTitle, chapInfo)
	}
	return dim.Render(reader.TruncateWidth(raw, width))
}

// RenderLine formats a single wrapped content line with subtle disguise chrome.
func RenderLine(id ThemeID, lineIdx int, line reader.WrappedLine, width int, lowColor bool, baseTime time.Time) string {
	prefixStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	textStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	if lowColor {
		prefixStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		textStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
	}

	if line.IsBlank {
		switch id {
		case ThemeCodeComment:
			if width < 46 {
				return prefixStyle.Render(fmt.Sprintf("%3d |", (lineIdx+1)%1000))
			}
			return prefixStyle.Render(fmt.Sprintf("%4d |", (lineIdx+1)%10000))
		default:
			return ""
		}
	}

	compact := width < 46
	ts := baseTime.Add(time.Duration(lineIdx%600) * time.Second).Format("15:04:05")

	var prefix string
	switch id {
	case ThemeOfficeCMD:
		if compact {
			prefix = "  > "
		} else if line.IsParagraph {
			prefix = fmt.Sprintf("[%s] [INFO] ", ts)
		} else {
			prefix = fmt.Sprintf("[%s] [ OK ] ", ts)
		}
	case ThemeLogTail:
		if compact {
			prefix = "  | "
		} else {
			wrk := (lineIdx % 4) + 1
			prefix = fmt.Sprintf("%s [DEBUG] [w-%d] ", ts, wrk)
		}
	case ThemeCodeComment:
		if compact {
			prefix = fmt.Sprintf("%3d// ", (lineIdx+1)%1000)
		} else {
			prefix = fmt.Sprintf("%4d // ", (lineIdx+1)%10000)
		}
	case ThemeBuildOutput:
		if compact {
			prefix = "  - "
		} else if line.IsParagraph {
			prefix = "  [verify] "
		} else {
			prefix = "  [detail] "
		}
	default:
		prefix = "  "
	}

	avail := width - len(prefix)
	if avail < 8 {
		avail = 8
	}
	body := reader.TruncateWidth(line.Text, avail)
	return prefixStyle.Render(prefix) + textStyle.Render(body)
}

// RenderFooter encodes progress, chapter count, and sync status as harmless system metrics.
func RenderFooter(id ThemeID, width int, meta RenderMeta) string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	if meta.LowColor {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	}

	pct := 0
	if meta.TotalLines > 1 {
		pct = (meta.LineOffset * 100) / (meta.TotalLines - 1)
		if pct > 100 {
			pct = 100
		}
	}
	totalChap := meta.ChapterTotal
	if totalChap <= 0 {
		totalChap = meta.ChapterIndex + 1
	}

	autoTag := ""
	if meta.AutoScroll {
		autoTag = " | AUTO"
	}
	hintTag := ""
	if meta.Hint != "" {
		hintTag = " | " + meta.Hint
	}

	var raw string
	switch id {
	case ThemeOfficeCMD:
		raw = fmt.Sprintf("Status: Running | Pkg: %d/%d | Buf: %d%% | Sync: %s%s%s",
			meta.ChapterIndex+1, totalChap, pct, meta.SyncStatus, autoTag, hintTag)
	case ThemeLogTail:
		raw = fmt.Sprintf("[METRICS] chunk=%d/%d offset=%d%% ack=%s%s%s",
			meta.ChapterIndex+1, totalChap, pct, meta.SyncStatus, autoTag, hintTag)
	case ThemeCodeComment:
		raw = fmt.Sprintf("-- VIEW --  %d/%d  %d%%  sync:%s%s%s",
			meta.ChapterIndex+1, totalChap, pct, meta.SyncStatus, autoTag, hintTag)
	case ThemeBuildOutput:
		raw = fmt.Sprintf("Modules: %d/%d verified (%d%%) | cache=%s%s%s",
			meta.ChapterIndex+1, totalChap, pct, meta.SyncStatus, autoTag, hintTag)
	default:
		raw = fmt.Sprintf("lines %d/%d (%d%%) | ch %d/%d | %s%s%s",
			meta.LineOffset+1, maxInt(meta.TotalLines, 1), pct, meta.ChapterIndex+1, totalChap, meta.SyncStatus, autoTag, hintTag)
	}

	return dim.Render(reader.TruncateWidth(raw, width))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// RenderDivider draws a subtle monochrome horizontal separator.
func RenderDivider(width int, lowColor bool) string {
	style := lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	if lowColor {
		style = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	}
	if width <= 0 {
		return ""
	}
	return style.Render(strings.Repeat("-", width))
}
