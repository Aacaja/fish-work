package reader

import (
	"strings"
	"unicode"

	"github.com/mattn/go-runewidth"
)

// WrappedLine represents one rendered line inside a chapter along with its starting rune offset.
type WrappedLine struct {
	Text          string
	StartRune     int
	IsParagraph   bool
	IsBlank       bool
	ParagraphIdx  int
}

// LayoutChapter normalizes and wraps chapter text into display lines of at most maxWidth columns.
// It uses East Asian width metrics so CJK + ASCII mixed lines never overflow or tear borders in Windows CMD.
func LayoutChapter(raw string, maxWidth int, indentParagraph bool) ([]WrappedLine, int) {
	if maxWidth < 16 {
		maxWidth = 16
	}
	normalized := normalizeText(raw)
	if normalized == "" {
		return []WrappedLine{{Text: "(empty segment)", StartRune: 0}}, 0
	}

	rawParas := strings.Split(normalized, "\n")
	lines := make([]WrappedLine, 0, len(rawParas)*2)
	runeCursor := 0
	paraIdx := 0

	for _, p := range rawParas {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		if paraIdx > 0 {
			lines = append(lines, WrappedLine{
				Text:         "",
				StartRune:    runeCursor,
				IsBlank:      true,
				ParagraphIdx: paraIdx,
			})
		}

		prefix := ""
		if indentParagraph {
			prefix = "　　"
		}
		wrapped := wrapParagraph(trimmed, maxWidth, prefix, runeCursor, paraIdx)
		lines = append(lines, wrapped...)
		runeCursor += len([]rune(trimmed)) + 1
		paraIdx++
	}

	if len(lines) == 0 {
		return []WrappedLine{{Text: "(empty segment)", StartRune: 0}}, 0
	}
	return lines, runeCursor
}

func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	// Strip common HTML line breaks if a source leaks raw tags.
	replacer := strings.NewReplacer(
		"<br/>", "\n",
		"<br />", "\n",
		"<br>", "\n",
		"<p>", "",
		"</p>", "\n",
		"&nbsp;", " ",
		"&emsp;", "　",
		"&quot;", "\"",
		"&amp;", "&",
		"&lt;", "<",
		"&gt;", ">",
	)
	s = replacer.Replace(s)
	return strings.TrimSpace(s)
}

func wrapParagraph(text string, maxWidth int, firstPrefix string, baseRuneOffset int, paraIdx int) []WrappedLine {
	runes := []rune(text)
	var out []WrappedLine

	curPrefix := firstPrefix
	curWidth := runewidth.StringWidth(curPrefix)
	var buf strings.Builder
	buf.WriteString(curPrefix)
	lineStartRune := baseRuneOffset
	lineRuneCount := 0
	isFirst := true

	flush := func() {
		out = append(out, WrappedLine{
			Text:         buf.String(),
			StartRune:    lineStartRune,
			IsParagraph:  isFirst,
			ParagraphIdx: paraIdx,
		})
		isFirst = false
		lineStartRune += lineRuneCount
		lineRuneCount = 0
		buf.Reset()
		curWidth = 0
	}

	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '\t' {
			r = ' '
		}
		if unicode.IsControl(r) {
			lineRuneCount++
			continue
		}
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			rw = 1
		}
		if curWidth+rw > maxWidth && buf.Len() > 0 {
			flush()
		}
		buf.WriteRune(r)
		curWidth += rw
		lineRuneCount++
	}
	if buf.Len() > 0 {
		flush()
	}
	return out
}

// LineForRuneOffset finds the best wrapped line index corresponding to a rune offset.
func LineForRuneOffset(lines []WrappedLine, targetRune int) int {
	if len(lines) == 0 || targetRune <= 0 {
		return 0
	}
	best := 0
	for i, ln := range lines {
		if ln.StartRune <= targetRune {
			best = i
		} else {
			break
		}
	}
	return best
}

// TruncateWidth truncates a string cleanly to fit within maxCols display columns.
func TruncateWidth(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= maxCols {
		return s
	}
	if maxCols <= 1 {
		return runewidth.Truncate(s, maxCols, "")
	}
	return runewidth.Truncate(s, maxCols, "…")
}

// PadWidth pads a string with spaces on the right to reach targetCols display columns.
func PadWidth(s string, targetCols int) string {
	s = TruncateWidth(s, targetCols)
	w := runewidth.StringWidth(s)
	if w >= targetCols {
		return s
	}
	return s + strings.Repeat(" ", targetCols-w)
}
