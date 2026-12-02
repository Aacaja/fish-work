package sync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aacaja/fish-work/internal/api"
)

func TestObfuscatedChapterCache(t *testing.T) {
	dir := t.TempDir()
	cache := NewChapterCache(dir, 3)

	secretText := "绝密修仙小说正文内容，绝不能明文落盘。"
	cache.PutChapter("https://book/1", 0, secretText)

	got, ok := cache.GetChapter("https://book/1", 0)
	if !ok || got != secretText {
		t.Fatalf("cache round-trip mismatch: ok=%v got=%q", ok, got)
	}

	// Verify on-disk file is obfuscated and doesn't contain plaintext
	entries, err := os.ReadDir(filepath.Join(dir, "blobs"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 blob file, got %d err=%v", len(entries), err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "blobs", entries[0].Name()))
	if strings.Contains(string(raw), "修仙") {
		t.Fatalf("cache blob leaked plaintext on disk!")
	}
}

func TestProgressResolve(t *testing.T) {
	dir := t.TempDir()
	pm := NewProgressManager(dir)

	book := api.Book{
		BookURL:         "https://book/1",
		DurChapterIndex: 10,
		DurChapterPos:   0,
		DurChapterTime:  1000,
	}

	// Initially cloud wins
	idx, pos, src := pm.ResolvePosition(book)
	if idx != 10 || pos != 0 || src != "cloud" {
		t.Fatalf("expected cloud pos (10,0), got (%d,%d,%s)", idx, pos, src)
	}

	// Local update is newer -> local wins
	pm.UpdateLocal(book.BookURL, 12, 345, "第13章")
	idx, pos, src = pm.ResolvePosition(book)
	if idx != 12 || pos != 345 || src != "local" {
		t.Fatalf("expected local pos (12,345), got (%d,%d,%s)", idx, pos, src)
	}
}
