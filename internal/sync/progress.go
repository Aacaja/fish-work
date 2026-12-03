package sync

import (
	"context"
	"sync"
	"time"

	"windiag/internal/api"
)

// ProgressRecord tracks in-session position for one item in RAM only.
type ProgressRecord struct {
	BookURL      string
	ChapterIndex int
	ChapterTitle string
	CharPos      int
	UpdatedAtMs  int64
	SyncedAtMs   int64
}

// ProgressManager manages strictly in-memory session progress and remote cloud sync.
// Zero bytes are written to local disk.
type ProgressManager struct {
	mu      sync.RWMutex
	records map[string]ProgressRecord
}

// NewProgressManager creates an empty RAM-only progress manager.
func NewProgressManager() *ProgressManager {
	return &ProgressManager{
		records: map[string]ProgressRecord{},
	}
}

// Get returns the in-session progress record for an item if available.
func (p *ProgressManager) Get(bookURL string) (ProgressRecord, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	rec, ok := p.records[bookURL]
	return rec, ok
}

// UpdateLocal updates progress in RAM only.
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
	return rec
}

// ResolvePosition merges remote progress with current RAM session progress and picks the fresher position.
func (p *ProgressManager) ResolvePosition(book api.Book) (int, int, string) {
	cloudIdx := int(book.DurChapterIndex)
	cloudPos := int(book.DurChapterPos)
	cloudTime := int64(book.DurChapterTime)

	local, ok := p.Get(book.BookURL)
	if !ok {
		return cloudIdx, cloudPos, "cloud"
	}

	if local.UpdatedAtMs > cloudTime && cloudTime > 0 {
		return local.ChapterIndex, local.CharPos, "session"
	}
	if local.ChapterIndex == cloudIdx && cloudPos == 0 && local.CharPos > 0 {
		return local.ChapterIndex, local.CharPos, "merged"
	}
	if cloudTime == 0 && local.UpdatedAtMs > 0 {
		if local.ChapterIndex >= cloudIdx {
			return local.ChapterIndex, local.CharPos, "session"
		}
	}
	return cloudIdx, cloudPos, "cloud"
}

// PushCloud syncs reading progress directly to the remote server.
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
	return nil
}
