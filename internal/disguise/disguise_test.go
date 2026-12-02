package disguise

import (
	"strings"
	"testing"
	"time"

	"github.com/Aacaja/fish-work/internal/reader"
)

func TestAllThemesAndBossScenesRender(t *testing.T) {
	meta := RenderMeta{
		DisplayTitle: "KB5044284-Update-12",
		ChapterTitle: "第一章",
		ChapterIndex: 3,
		ChapterTotal: 100,
		LineOffset:   5,
		TotalLines:   40,
		SyncStatus:   "OK",
		Masked:       true,
	}
	sample := reader.WrappedLine{Text: "这是测试正文内容", IsParagraph: true}

	for _, th := range AllThemes {
		h := RenderHeader(th, 80, meta)
		l := RenderLine(th, 0, sample, 80, false, time.Now())
		f := RenderFooter(th, 80, meta)
		if h == "" || l == "" || f == "" {
			t.Fatalf("theme %s returned empty render output", th)
		}
	}

	for _, sc := range AllBossScenes {
		bs := NewBossState(sc)
		bs.Tick()
		bs.ShellInput = "ipconfig"
		bs.SubmitFakeCommand()
		out := bs.Render(90, 24, false)
		if strings.TrimSpace(out) == "" {
			t.Fatalf("boss scene %s rendered empty screen", sc)
		}
	}

	alias1 := MaskTitle("u1", "凡人修仙传", true, nil)
	alias2 := MaskTitle("u1", "凡人修仙传", true, nil)
	if alias1 != alias2 || strings.Contains(alias1, "凡人") {
		t.Fatalf("expected deterministic masked alias, got %q / %q", alias1, alias2)
	}
}
