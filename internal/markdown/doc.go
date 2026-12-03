package markdown

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Aacaja/fish-work/internal/reader"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// HeadingAnchor records where a Markdown section heading lands in the compiled view.
type HeadingAnchor struct {
	Title string
	Level int
	Line  int
}

// Document holds a loaded Markdown file along with its compiled ANSI lines and raw fallback.
type Document struct {
	Path      string
	Title     string
	Raw       string
	Lines     []string // pre-styled lines (compiled Markdown or raw source)
	Headings  []HeadingAnchor
	WrapWidth int
	LowColor  bool
	RawMode   bool
	InlineAt  int // preferred line index for inline novel box embedding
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

- [x] **Runtime**: Go 1.24 / HTTP2 reverse proxy with connection pooling
- [x] **Config Store**: Layered YAML + environment override (read-only mount in production)
- [ ] **Health Checks**: Liveness probe on ` + "`/healthz`" + `, readiness probe on ` + "`/readyz`" + `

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

- If latency p99 rises above ` + "`180ms`" + `, inspect upstream keep-alive pool exhaustion first.
- For intermittent ` + "`502`" + ` responses during rolling restarts, verify graceful drain timeout (>= 15s).
- Escalation runbook is maintained in the shared engineering wiki under **Ops / Gateway**.
`
	return &Document{
		Path:  "PROJECT_NOTES.md",
		Title: "PROJECT_NOTES.md",
		Raw:   raw,
	}
}

// Render compiles (or raw-wraps) the Markdown document to fit width columns with CJK-safe wrapping.
func (d *Document) Render(width int, lowColor bool, rawMode bool) {
	if width < 24 {
		width = 24
	}
	if d.WrapWidth == width && d.LowColor == lowColor && d.RawMode == rawMode && len(d.Lines) > 0 {
		return
	}
	d.WrapWidth = width
	d.LowColor = lowColor
	d.RawMode = rawMode

	if rawMode {
		d.renderRaw(width, lowColor)
		return
	}
	if err := d.renderCompiled(width, lowColor); err != nil {
		d.renderRaw(width, lowColor)
	}
}

// Wrap keeps backwards compatibility with callers that only pass width (defaults to compiled view).
func (d *Document) Wrap(width int) {
	d.Render(width, d.LowColor, d.RawMode)
}

func (d *Document) renderCompiled(width int, lowColor bool) error {
	var opts []glamour.TermRendererOption
	opts = append(opts, glamour.WithWordWrap(maxInt(width-2, 20)))

	if lowColor {
		st := styles.ASCIIStyleConfig
		st.H1.Prefix = ""
		st.H2.Prefix = ""
		st.H3.Prefix = ""
		margin := uint(1)
		st.Document.Margin = &margin
		opts = append(opts, glamour.WithStyles(st))
	} else {
		st := styles.DarkStyleConfig
		// Strip raw Markdown # hashes so headings look genuinely compiled
		st.H1.Prefix = ""
		st.H1.Suffix = ""
		st.H2.Prefix = ""
		st.H3.Prefix = ""
		st.H4.Prefix = ""
		st.H5.Prefix = ""
		st.H6.Prefix = ""
		margin := uint(1)
		st.Document.Margin = &margin
		opts = append(opts, glamour.WithStyles(st))
	}

	r, err := glamour.NewTermRenderer(opts...)
	if err != nil {
		return err
	}

	compiled, err := r.Render(d.Raw)
	if err != nil {
		return err
	}

	// Extract raw headings in order so we can locate their compiled line anchors.
	rawHeadings := extractRawHeadings(d.Raw)

	rawRenderedLines := strings.Split(strings.TrimRight(compiled, "\n"), "\n")
	out := make([]string, 0, len(rawRenderedLines)+16)

	for _, ln := range rawRenderedLines {
		plain := strings.TrimSpace(ansi.Strip(ln))
		if plain == "" {
			// Avoid stacking multiple consecutive blank lines
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
			continue
		}
		// Guarantee CJK Chinese paragraphs without spaces never overflow width
		if ansi.StringWidth(ln) > width {
			wrapped := ansi.Hardwrap(ln, width, true)
			for _, sub := range strings.Split(wrapped, "\n") {
				out = append(out, ansi.Truncate(sub, width, ""))
			}
		} else {
			out = append(out, ln)
		}
	}

	if len(out) == 0 {
		out = append(out, "(empty document)")
	}

	// Map heading anchors to compiled line indices
	anchors := make([]HeadingAnchor, 0, len(rawHeadings))
	searchFrom := 0
	for _, rh := range rawHeadings {
		for i := searchFrom; i < len(out); i++ {
			plain := strings.TrimSpace(ansi.Strip(out[i]))
			if plain != "" && strings.Contains(plain, rh.Title) {
				anchors = append(anchors, HeadingAnchor{
					Title: rh.Title,
					Level: rh.Level,
					Line:  i,
				})
				searchFrom = i + 1
				break
			}
		}
	}

	d.Lines = out
	d.Headings = anchors
	d.InlineAt = chooseInlineSlot(anchors, len(out))
	return nil
}

func (d *Document) renderRaw(width int, lowColor bool) {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("248"))
	if lowColor {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
	}
	normalized := strings.ReplaceAll(strings.ReplaceAll(d.Raw, "\r\n", "\n"), "\r", "\n")
	srcLines := strings.Split(normalized, "\n")
	out := make([]string, 0, len(srcLines))
	var anchors []HeadingAnchor

	for _, ln := range srcLines {
		trimmed := strings.TrimSpace(ln)
		if lvl, title, ok := parseHeadingLine(trimmed); ok {
			anchors = append(anchors, HeadingAnchor{Title: title, Level: lvl, Line: len(out)})
		}
		if trimmed == "" {
			out = append(out, "")
			continue
		}
		wrapped, _ := reader.LayoutChapter(ln, width, false)
		for _, w := range wrapped {
			out = append(out, dim.Render(w.Text))
		}
	}
	if len(out) == 0 {
		out = append(out, "(empty document)")
	}
	d.Lines = out
	d.Headings = anchors
	d.InlineAt = chooseInlineSlot(anchors, len(out))
}

// RenderLine safely returns a single pre-styled line clamped to width without breaking ANSI codes.
func RenderLine(line string, width int) string {
	if line == "" {
		return ""
	}
	if ansi.StringWidth(line) <= width {
		return line
	}
	return ansi.Truncate(line, width, "")
}

// NextHeadingLine returns the next heading line index strictly after curLine (or wraps around).
func (d *Document) NextHeadingLine(curLine int) (int, string, bool) {
	if len(d.Headings) == 0 {
		return curLine, "", false
	}
	for _, h := range d.Headings {
		if h.Line > curLine {
			return h.Line, h.Title, true
		}
	}
	return d.Headings[0].Line, d.Headings[0].Title, true
}

// PrevHeadingLine returns the previous heading line index strictly before curLine (or wraps around).
func (d *Document) PrevHeadingLine(curLine int) (int, string, bool) {
	if len(d.Headings) == 0 {
		return curLine, "", false
	}
	for i := len(d.Headings) - 1; i >= 0; i-- {
		if d.Headings[i].Line < curLine {
			return d.Headings[i].Line, d.Headings[i].Title, true
		}
	}
	last := d.Headings[len(d.Headings)-1]
	return last.Line, last.Title, true
}

func extractRawHeadings(raw string) []HeadingAnchor {
	normalized := strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(normalized, "\n")
	inFence := false
	var out []HeadingAnchor
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if lvl, title, ok := parseHeadingLine(t); ok {
			out = append(out, HeadingAnchor{Title: title, Level: lvl})
		}
	}
	return out
}

func parseHeadingLine(trimmed string) (int, string, bool) {
	lvl := 0
	for lvl < len(trimmed) && trimmed[lvl] == '#' {
		lvl++
	}
	if lvl >= 1 && lvl <= 6 && len(trimmed) > lvl && trimmed[lvl] == ' ' {
		title := strings.TrimSpace(trimmed[lvl+1:])
		title = strings.TrimRight(title, "# ")
		title = strings.ReplaceAll(title, "**", "")
		title = strings.ReplaceAll(title, "`", "")
		if title != "" {
			return lvl, title, true
		}
	}
	return 0, "", false
}

func chooseInlineSlot(anchors []HeadingAnchor, totalLines int) int {
	for _, h := range anchors {
		if h.Level == 2 && h.Line >= 3 {
			return minInt(h.Line+1, totalLines)
		}
	}
	return minInt(totalLines, maxInt(totalLines/3, 3))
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
	modeTag := "RENDERED"
	if d.RawMode {
		modeTag = "SOURCE"
	}
	return fmt.Sprintf("DOC [%s] // %s  [line %d/%d (%d%%)]", modeTag, d.Title, scrollLine+1, maxInt(totalLines, 1), pct)
}
