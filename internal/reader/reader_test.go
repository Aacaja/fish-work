package reader

import (
	"strings"
	"testing"

	"github.com/Aacaja/fish-work/internal/api"
	"github.com/mattn/go-runewidth"
)

func TestLayoutChapterCJKAndOffset(t *testing.T) {
	raw := "第一段中文测试内容，包含English单词和标点符号，用来验证精确折行不越界。\n\n第二段继续测试换行与段落缩进表现。"
	maxW := 24
	lines, total := LayoutChapter(raw, maxW, true)
	if total == 0 || len(lines) < 4 {
		t.Fatalf("expected wrapped lines, got len=%d total=%d", len(lines), total)
	}
	for i, ln := range lines {
		if w := runewidth.StringWidth(ln.Text); w > maxW {
			t.Fatalf("line %d exceeds maxWidth %d (got %d): %q", i, maxW, w, ln.Text)
		}
	}
	// Find line for a mid-text rune offset and ensure monotonic mapping
	idx := LineForRuneOffset(lines, 18)
	if idx <= 0 || idx >= len(lines) {
		t.Fatalf("unexpected line index %d for offset 18", idx)
	}
}

func TestPurifyReplaceRules(t *testing.T) {
	rules := CompileRules([]api.ReplaceRule{
		{Name: "ad", Pattern: `请收藏本站\S+`, Replacement: "", IsEnabled: true, IsRegex: true, ScopeContent: true},
		{Name: "plain", Pattern: "广告词", Replacement: "", IsEnabled: true, IsRegex: false, Scope: "测试书", ScopeContent: true},
		{Name: "invalid_java_re", Pattern: `(?<=foo)bar`, Replacement: "baz", IsEnabled: true, IsRegex: true, ScopeContent: true},
		{Name: "disabled", Pattern: "保留我", Replacement: "", IsEnabled: false, ScopeContent: true},
	})

	input := "正文开始。请收藏本站abc.com 广告词 保留我。"
	got := Purify(input, "测试书", "src1", false, rules)
	if strings.Contains(got, "请收藏本站") || strings.Contains(got, "广告词") {
		t.Fatalf("expected ads stripped, got %q", got)
	}
	if !strings.Contains(got, "保留我") {
		t.Fatalf("disabled rule should not apply, got %q", got)
	}
}
