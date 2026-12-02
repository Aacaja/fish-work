package sync

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/Aacaja/fish-work/internal/api"
	"github.com/Aacaja/fish-work/internal/config"
)

// ChapterCache stores obfuscated chapter text & catalogs on disk with LRU eviction.
type ChapterCache struct {
	dir        string
	maxEntries int
	mu         sync.Mutex
}

// NewChapterCache initializes the stealth local cache directory.
func NewChapterCache(dataDir string, maxEntries int) *ChapterCache {
	if maxEntries <= 0 {
		maxEntries = 120
	}
	dir := filepath.Join(dataDir, "blobs")
	_ = os.MkdirAll(dir, 0o700)
	return &ChapterCache{
		dir:        dir,
		maxEntries: maxEntries,
	}
}

func hashKey(kind, bookURL string, index int) string {
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%s|%d", kind, bookURL, index)))
	return "blob_" + hex.EncodeToString(h[:10]) + ".dat"
}

// GetChapter returns cached chapter text if present.
func (c *ChapterCache) GetChapter(bookURL string, index int) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	path := filepath.Join(c.dir, hashKey("chap", bookURL, index))
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(config.ObfuscateBytes(raw)), true
}

// PutChapter saves obfuscated chapter text and enforces LRU capacity.
func (c *ChapterCache) PutChapter(bookURL string, index int, text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if text == "" {
		return
	}
	path := filepath.Join(c.dir, hashKey("chap", bookURL, index))
	_ = os.WriteFile(path, config.ObfuscateBytes([]byte(text)), 0o600)
	c.evictLocked()
}

// GetCatalog returns cached chapter list if present.
func (c *ChapterCache) GetCatalog(bookURL string) ([]api.Chapter, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	path := filepath.Join(c.dir, hashKey("toc", bookURL, 0))
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	plain := config.ObfuscateBytes(raw)
	var chapters []api.Chapter
	if err := json.Unmarshal(plain, &chapters); err != nil {
		return nil, false
	}
	return chapters, true
}

// PutCatalog stores an obfuscated chapter list on disk.
func (c *ChapterCache) PutCatalog(bookURL string, chapters []api.Chapter) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(chapters) == 0 {
		return
	}
	raw, err := json.Marshal(chapters)
	if err != nil {
		return
	}
	path := filepath.Join(c.dir, hashKey("toc", bookURL, 0))
	_ = os.WriteFile(path, config.ObfuscateBytes(raw), 0o600)
}

func (c *ChapterCache) evictLocked() {
	entries, err := os.ReadDir(c.dir)
	if err != nil || len(entries) <= c.maxEntries {
		return
	}
	type fileItem struct {
		path  string
		mtime int64
	}
	items := make([]fileItem, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, fileItem{
			path:  filepath.Join(c.dir, e.Name()),
			mtime: info.ModTime().UnixNano(),
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].mtime < items[j].mtime })
	toRemove := len(items) - c.maxEntries
	for i := 0; i < toRemove; i++ {
		_ = os.Remove(items[i].path)
	}
}
