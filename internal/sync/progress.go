package sync

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Aacaja/fish-work/internal/api"
	"github.com/Aacaja/fish-work/internal/config"
)

// ProgressRecord stores the exact local reading state for one book.
type ProgressRecord struct {
	BookURL      string `json:"u"`
	ChapterIndex int    `json:"c"`
	ChapterTitle string `json:"t"`
	CharPos      int    `json:"p"`
	UpdatedAtMs  int64  `json:"m"`
	SyncedAtMs   int64  `json:"s"`
}

// ProgressManager manages local progress persistence and cloud sync with Reader3.
type ProgressManager struct {
	filePath string
	mu       sync.RWMutex
	records  map[string]ProgressRecord
}

// NewProgressManager loads or creates the obfuscated local progress database.
func NewProgressManager(dataDir string) *ProgressManager {
	pm := &ProgressManager{
		filePath: filepath.Join(dataDir, "metrics.bin"),
		records:  map[string]ProgressRecord{},
	}
	pm.load()
	return pm
}

func (p *ProgressManager) load() {
	raw, err := os.ReadFile(p.filePath)
	if err != nil {
		return
	}
	plain := config.ObfuscateBytes(raw)
	var recs map[string]ProgressRecord
	if err := json.Unmarshal(plain, &recs); err == nil && recs != nil {
		p.records = recs
	}
}

func (p *ProgressManager) saveLocked() {
	raw, err := json.Marshal(p.records)
	if err != nil {
		return
	}
	tmp := p.filePath + ".tmp"
	if err := os.WriteFile(tmp, config.ObfuscateBytes(raw), 0o600); err == nil {
		_ = os.Rename(tmp, p.filePath)
	}
}

// Get returns the local progress record for a book if available.
func (p *ProgressManager) Get(bookURL string) (ProgressRecord, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	rec, ok := p.records[bookURL]
	return rec, ok
}

// UpdateLocal updates and persists local progress immediately.
func (p *ProgressManager) UpdateLocal(bookURL string, chapterIndex, charPos int, title string) ProgressRecord {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec := p.records[bookURL]
	rec.BookURL = bookURL
	rec.ChapterIndex = chapterIndex
	rec.CharPos = charPos
	if title != "" {
		rec.ChapterTitle = title
	}
	rec.UpdatedAtMs = time.Now().UnixMilli()
	p.records[bookURL] = rec
	p.saveLocked()
	return rec
}

// ResolvePosition merges cloud book progress with local progress and picks the fresher position.
// Returns (chapterIndex, charPos, sourceLabel).
func (p *ProgressManager) ResolvePosition(book api.Book) (int, int, string) {
	cloudIdx := int(book.DurChapterIndex)
	cloudPos := int(book.DurChapterPos)
	cloudTime := int64(book.DurChapterTime)

	local, ok := p.Get(book.BookURL)
	if !ok {
		return cloudIdx, cloudPos, "cloud"
	}

	// If local is strictly newer than cloud timestamp, prefer local.
	if local.UpdatedAtMs > cloudTime && cloudTime > 0 {
		return local.ChapterIndex, local.CharPos, "local"
	}
	// Same chapter: keep the finer local character offset if cloud pos is 0.
	if local.ChapterIndex == cloudIdx && cloudPos == 0 && local.CharPos > 0 {
		return local.ChapterIndex, local.CharPos, "merged"
	}
	if cloudTime == 0 && local.UpdatedAtMs > 0 {
		// Server didn't provide timestamp; trust whichever chapter is further ahead or local.
		if local.ChapterIndex >= cloudIdx {
			return local.ChapterIndex, local.CharPos, "local"
		}
	}
	return cloudIdx, cloudPos, "cloud"
}

// PushCloud syncs a book's reading progress to Reader3 and marks SyncedAtMs on success.
func (p *ProgressManager) PushCloud(ctx context.Context, client *api.Client, bookURL string, chapterIndex, charPos int, title string) error {
	if client == nil || bookURL == "" {
		return nil
	}
	if err := client.SaveBookProgress(ctx, bookURL, chapterIndex, charPos, title); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	rec := p.records[bookURL]
	rec.BookURL = bookURL
	rec.ChapterIndex = chapterIndex
	rec.CharPos = charPos
	if title != "" {
		rec.ChapterTitle = title
	}
	now := time.Now().UnixMilli()
	if rec.UpdatedAtMs == 0 {
		rec.UpdatedAtMs = now
	}
	rec.SyncedAtMs = now
	p.records[bookURL] = rec
	p.saveLocked()
	return nil
}
