package markdown

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestDiscoverAndCompiledMarkdown(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "guide.md"), []byte("# Guide\nHello world"), 0o600)
	md := "# 项目架构文档\n\n" +
		"这是一段非常长的无空格中文段落用来验证在终端指定宽度下编译渲染之后绝对不会溢出边界并且保持美观直观的阅读体验。\n\n" +
		"## 核心模块\n\n" +
		"| 模块 | 说明 | 状态 |\n" +
		"| --- | --- | --- |\n" +
		"| auth | 认证服务 | 正常 |\n" +
		"| sync | 进度同步 | 运行中 |\n\n" +
		"- [x] 支持**粗体**与`行内代码`\n" +
		"- [ ] 支持[文档链接](https://reader.acaja.vip)\n\n" +
		"## 部署命令\n\n" +
		"```go\nfunc main() {\n\tfmt.Println(\"ok\")\n}\n```\n"
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte(md), 0o600)

	files, err := DiscoverMarkdownFiles(dir)
	if err != nil || len(files) != 2 {
		t.Fatalf("expected 2 md files, got %v err=%v", files, err)
	}
	if filepath.Base(files[0]) != "README.md" {
		t.Fatalf("expected README.md prioritized first, got %s", files[0])
	}

	doc, err := LoadFile(files[0])
	if err != nil {
		t.Fatalf("LoadFile failed: %v", err)
	}

	maxW := 56
	doc.Render(maxW, false, false)
	if len(doc.Lines) < 10 {
		t.Fatalf("expected compiled lines >= 10, got %d", len(doc.Lines))
	}

	joinedPlain := ansi.Strip(strings.Join(doc.Lines, "\n"))
	// Verify compiled output removed raw markdown syntax markers
	if strings.Contains(joinedPlain, "## 核心模块") {
		t.Fatalf("expected compiled heading without raw '##', got:\n%s", joinedPlain)
	}
	if strings.Contains(joinedPlain, "```go") {
		t.Fatalf("expected compiled code block without raw fence, got:\n%s", joinedPlain)
	}
	if strings.Contains(joinedPlain, "**粗体**") {
		t.Fatalf("expected compiled bold without raw '**', got:\n%s", joinedPlain)
	}
	if !strings.Contains(joinedPlain, "项目架构文档") || !strings.Contains(joinedPlain, "认证服务") {
		t.Fatalf("expected compiled text to preserve Chinese content and table cells")
	}

	// Verify CJK hard-wrapping never exceeds maxW
	for i, ln := range doc.Lines {
		if w := ansi.StringWidth(ln); w > maxW {
			t.Fatalf("compiled line %d exceeds width %d (got %d): %q", i, maxW, w, ansi.Strip(ln))
		}
	}

	// Verify heading outline anchors work
	if len(doc.Headings) < 2 {
		t.Fatalf("expected >= 2 heading anchors, got %+v", doc.Headings)
	}
	nextLine, nextTitle, ok := doc.NextHeadingLine(0)
	if !ok || nextLine <= 0 || nextTitle == "" {
		t.Fatalf("NextHeadingLine failed: line=%d title=%q ok=%v", nextLine, nextTitle, ok)
	}

	// Verify raw source toggle works cleanly
	doc.Render(maxW, false, true)
	rawPlain := ansi.Strip(strings.Join(doc.Lines, "\n"))
	if !strings.Contains(rawPlain, "## 核心模块") {
		t.Fatalf("expected raw source view to contain '## 核心模块'")
	}
}
