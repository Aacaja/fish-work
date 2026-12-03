package markdown

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Aacaja/fish-work/internal/reader"
	"github.com/charmbracelet/lipgloss"
)

// LineKind classifies a rendered Markdown line for subtle terminal styling.
type LineKind int

const (
	KindNormal LineKind = iota
	KindH1
	KindH2
	KindH3
	KindCodeFence
	KindCodeBody
	KindQuote
	KindList
	KindRule
	KindTable
	KindBlank
)

// DocLine is one wrapped terminal display line from a Markdown file.
type DocLine struct {
	Text string
	Kind LineKind
}

// Document holds a loaded Markdown file and its wrapped display lines.
type Document struct {
	Path      string
	Title     string
	Raw       string
	Lines     []DocLine
	WrapWidth int
	InlineAt  int // preferred line index for inline slot embedding
}

// DiscoverMarkdownFiles returns all .md files under path (or just path itself if it's a file).
func DiscoverMarkdownFiles(target string) ([]string, error) {
	info, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{target}, nil
	}

	var files []string
	err = filepath.WalkDir(target, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "vendor" || name == "dist" || name == "target" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext == ".md" || ext == ".markdown" || ext == ".txt" {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool {
		// Prioritize README.md at the top
		bi := strings.ToLower(filepath.Base(files[i]))
		bj := strings.ToLower(filepath.Base(files[j]))
		if bi == "readme.md" && bj != "readme.md" {
			return true
		}
		if bj == "readme.md" && bi != "readme.md" {
			return false
		}
		return files[i] < files[j]
	})
	return files, nil
}

// LoadFile reads a Markdown file from disk (strictly read-only).
func LoadFile(path string) (*Document, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return &Document{
		Path:  path,
		Title: filepath.Base(path),
		Raw:   string(raw),
	}, nil
}

// BuiltinFallbackDoc provides a realistic project architecture Markdown doc when no --doc file is given.
func BuiltinFallbackDoc() *Document {
	raw := `# Enterprise Service Gateway — Architecture Notes

> Status: Active Maintenance | Owner: Platform Engineering | Last Reviewed: 2026-Q4

## 1. Overview

This document summarizes the runtime topology, configuration conventions, and release verification checklist for the internal service gateway.

- **Runtime**: Go 1.24 / HTTP2 reverse proxy with connection pooling
- **Config Store**: Layered YAML + environment override (read-only mount in production)
- **Health Checks**: Liveness probe on ` + "`/healthz`" + `, readiness probe on ` + "`/readyz`" + `

## 2. Module Responsibilities

| Module | Owner | SLA Target | Notes |
| :--- | :--- | :--- | :--- |
| auth-proxy | Core Infra | 99.95% | Token validation & session refresh |
| sync-worker | Data Ops | 99.90% | Incremental delta checkpointing |
| audit-sink | SecOps | 99.99% | Append-only structured telemetry |

## 3. Deployment Checklist

1. Verify upstream TLS certificate chain and cipher suite policy.
2. Confirm environment variables match the staging baseline diff.
3. Run smoke verification before shifting production traffic weights:

` + "```bash" + `
./scripts/verify-gateway.sh --env staging --timeout 30s
curl -fsS https://internal-gw.corp.local/readyz
` + "```" + `

## 4. Troubleshooting Notes

- If latency p99 rises above 180ms, inspect upstream keep-alive pool exhaustion first.
- For intermittent 502 responses during rolling restarts, verify graceful drain timeout (>= 15s).
- Escalation runbook is maintained in the shared engineering wiki under **Ops / Gateway**.
`
	return &Document{
		Path:  "PROJECT_NOTES.md",
		Title: "PROJECT_NOTES.md",
		Raw:   raw,
	}
}

// Wrap reflows the Markdown document cleanly to fit width columns with CJK awareness.
func (d *Document) Wrap(width int) {
	if width < 24 {
		width = 24
	}
	if d.WrapWidth == width && len(d.Lines) > 0 {
		return
	}
	d.WrapWidth = width

	normalized := strings.ReplaceAll(d.Raw, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	rawLines := strings.Split(normalized, "\n")

	out := make([]DocLine, 0, len(rawLines)*2)
	inCode := false
	inlineCandidate := -1

	for _, raw := range rawLines {
		trimmed := strings.TrimSpace(raw)

		if strings.HasPrefix(trimmed, "```") {
			inCode = !inCode
			out = append(out, DocLine{Text: reader.TruncateWidth(trimmed, width), Kind: KindCodeFence})
			continue
		}
		if inCode {
			// Preserve code indentation, wrap if exceeding width
			wrapped, _ := reader.LayoutChapter(raw, maxInt(width-4, 16), false)
			for _, w := range wrapped {
				out = append(out, DocLine{Text: "  " + w.Text, Kind: KindCodeBody})
			}
			continue
		}

		if trimmed == "" {
			out = append(out, DocLine{Text: "", Kind: KindBlank})
			continue
		}

		if trimmed == "---" || trimmed == "***" || trimmed == "___" {
			out = append(out, DocLine{Text: strings.Repeat("─", minInt(width, 72)), Kind: KindRule})
			continue
		}

		if strings.HasPrefix(trimmed, "# ") {
			title := strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			out = append(out, DocLine{Text: reader.TruncateWidth(title, width), Kind: KindH1})
			out = append(out, DocLine{Text: strings.Repeat("═", minInt(width, 60)), Kind: KindRule})
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			title := strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			out = append(out, DocLine{Text: reader.TruncateWidth("## "+title, width), Kind: KindH2})
			if inlineCandidate < 0 && len(out) > 4 {
				inlineCandidate = len(out)
			}
			continue
		}
		if strings.HasPrefix(trimmed, "### ") || strings.HasPrefix(trimmed, "#### ") {
			out = append(out, DocLine{Text: reader.TruncateWidth(trimmed, width), Kind: KindH3})
			continue
		}

		if strings.HasPrefix(trimmed, ">") {
			qbody := strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))
			wrapped, _ := reader.LayoutChapter(cleanInlineMD(qbody), maxInt(width-4, 16), false)
			for _, w := range wrapped {
				out = append(out, DocLine{Text: "│ " + w.Text, Kind: KindQuote})
			}
			continue
		}

		if strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|") {
			out = append(out, DocLine{Text: reader.TruncateWidth(trimmed, width), Kind: KindTable})
			continue
		}

		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || isOrderedList(trimmed) {
			cleaned := cleanInlineMD(trimmed)
			wrapped, _ := reader.LayoutChapter(cleaned, maxInt(width-2, 16), false)
			for i, w := range wrapped {
				if i == 0 {
					out = append(out, DocLine{Text: " " + w.Text, Kind: KindList})
				} else {
					out = append(out, DocLine{Text: "   " + w.Text, Kind: KindList})
				}
			}
			continue
		}

		cleaned := cleanInlineMD(trimmed)
		wrapped, _ := reader.LayoutChapter(cleaned, width, false)
		for _, w := range wrapped {
			out = append(out, DocLine{Text: w.Text, Kind: KindNormal})
		}
	}

	if len(out) == 0 {
		out = append(out, DocLine{Text: "(empty document)", Kind: KindNormal})
	}
	if inlineCandidate < 0 {
		inlineCandidate = minInt(len(out), maxInt(len(out)/3, 3))
	}
	d.Lines = out
	d.InlineAt = inlineCandidate
}

// RenderStyledLine applies low-key, VS Code / terminal-friendly styling to one DocLine.
func RenderStyledLine(ln DocLine, width int, lowColor bool) string {
	text := reader.TruncateWidth(ln.Text, width)
	if lowColor {
		switch ln.Kind {
		case KindH1, KindH2:
			return lipgloss.NewStyle().Foreground(lipgloss.Color("15")).Bold(true).Render(text)
		case KindH3:
			return lipgloss.NewStyle().Foreground(lipgloss.Color("7")).Bold(true).Render(text)
		case KindCodeFence, KindRule, KindQuote:
			return lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Render(text)
		case KindCodeBody:
			return lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Render(text)
		default:
			return lipgloss.NewStyle().Foreground(lipgloss.Color("7")).Render(text)
		}
	}

	switch ln.Kind {
	case KindH1:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("110")).Bold(true).Render(text)
	case KindH2:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("109")).Bold(true).Render(text)
	case KindH3:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("146")).Bold(true).Render(text)
	case KindCodeFence:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render(text)
	case KindCodeBody:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("150")).Render(text)
	case KindQuote:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(text)
	case KindRule:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("238")).Render(text)
	case KindTable:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("248")).Render(text)
	case KindList:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("251")).Render(text)
	default:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("250")).Render(text)
	}
}

func cleanInlineMD(s string) string {
	// Lightly clean markdown emphasis markers while keeping text crisp and readable.
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	return s
}

func isOrderedList(s string) bool {
	dot := strings.Index(s, ". ")
	if dot <= 0 || dot > 4 {
		return false
	}
	for i := 0; i < dot; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// SummaryHeader returns a clean terminal header line for the document.
func (d *Document) SummaryHeader(scrollLine, totalLines int) string {
	pct := 0
	if totalLines > 1 {
		pct = (scrollLine * 100) / (totalLines - 1)
		if pct > 100 {
			pct = 100
		}
	}
	return fmt.Sprintf("DOC // %s  [line %d/%d (%d%%)]", d.Title, scrollLine+1, maxInt(totalLines, 1), pct)
}
