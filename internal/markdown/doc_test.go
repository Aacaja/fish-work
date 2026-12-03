package markdown

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoverAndWrapMarkdown(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "guide.md"), []byte("# Guide\nHello world"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("# 项目说明\n\n> 引用段落\n\n## 二级标题\n\n```go\nfmt.Println(\"ok\")\n```\n\n- 列表条目一\n- 列表条目二\n"), 0o600)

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
	doc.Wrap(40)
	if len(doc.Lines) < 8 {
		t.Fatalf("expected wrapped lines >= 8, got %d", len(doc.Lines))
	}
	rendered := RenderStyledLine(doc.Lines[0], 40, false)
	if !strings.Contains(rendered, "项目说明") {
		t.Fatalf("expected rendered heading to contain title, got %q", rendered)
	}
}
