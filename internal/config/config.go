package config

import (
	"crypto/rand"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	DefaultAPIPrefix   = "/reader3"
	DefaultBossKey     = "`"
	DefaultRestoreKey  = "ctrl+r"
	DefaultWindowTitle = "Administrator: Command Prompt - windiag --monitor"
)

// Config holds purely in-memory runtime settings. Nothing is ever persisted to disk.
type Config struct {
	ServerURL             string
	APIPrefix             string
	Username              string
	Password              string
	BossKey               string
	RestoreKey            string
	AutoDisguiseBlur      bool
	AutoDisguiseIdleSec   int
	DisguiseTheme         string
	BossScene             string
	WindowTitle           string
	ScrollStep            int
	ContentWidth          int
	CompactLines          int
	AutoScrollSec         int
	MaskBookTitles        bool
	ApplyReplaceRules     bool
	SyncIntervalSec       int
	LocalCacheMaxChapters int
	LowColorMode          bool
	BookAliases           map[string]string
	DocPath               string
	DocMode               bool
	DocBoxStyle           string
	DocBoxPos             string
	DocBoxLines           int
}

// DefaultConfig returns memory-only defaults (zero disk writes, optional env overrides).
func DefaultConfig() *Config {
	cfg := &Config{
		ServerURL:             strings.TrimSpace(os.Getenv("WINDIAG_ENDPOINT")),
		APIPrefix:             DefaultAPIPrefix,
		Username:              strings.TrimSpace(os.Getenv("WINDIAG_USER")),
		BossKey:               DefaultBossKey,
		RestoreKey:            DefaultRestoreKey,
		AutoDisguiseBlur:      true,
		AutoDisguiseIdleSec:   60,
		DisguiseTheme:         "office-cmd",
		BossScene:             "office-diag",
		WindowTitle:           DefaultWindowTitle,
		ScrollStep:            3,
		ContentWidth:          0,
		CompactLines:          0,
		AutoScrollSec:         0,
		MaskBookTitles:        true,
		ApplyReplaceRules:     true,
		SyncIntervalSec:       15,
		LocalCacheMaxChapters: 80,
		LowColorMode:          false,
		BookAliases:           map[string]string{},
		DocBoxStyle:           "quote",
		DocBoxPos:             "bottom",
		DocBoxLines:           5,
	}
	cfg.Normalize()
	return cfg
}

// Normalize ensures sane bounds on runtime configuration values.
func (c *Config) Normalize() {
	if c.APIPrefix == "" {
		c.APIPrefix = DefaultAPIPrefix
	}
	if c.BossKey == "" {
		c.BossKey = DefaultBossKey
	}
	if c.RestoreKey == "" {
		c.RestoreKey = DefaultRestoreKey
	}
	if c.DisguiseTheme == "" {
		c.DisguiseTheme = "office-cmd"
	}
	if c.BossScene == "" {
		c.BossScene = "office-diag"
	}
	if c.WindowTitle == "" {
		c.WindowTitle = DefaultWindowTitle
	}
	if c.ScrollStep <= 0 {
		c.ScrollStep = 3
	}
	if c.SyncIntervalSec <= 0 {
		c.SyncIntervalSec = 15
	}
	if c.LocalCacheMaxChapters <= 0 {
		c.LocalCacheMaxChapters = 80
	}
	if c.BookAliases == nil {
		c.BookAliases = map[string]string{}
	}
	if c.DocBoxStyle == "" {
		c.DocBoxStyle = "quote"
	}
	if c.DocBoxPos == "" {
		c.DocBoxPos = "bottom"
	}
	if c.DocBoxLines <= 0 {
		c.DocBoxLines = 5
	}
}

// LegacyCacheDirs returns directories created by earlier versions (<= v1.2.2) for one-shot --wipe cleanup.
func LegacyCacheDirs() []string {
	var dirs []string
	if env := strings.TrimSpace(os.Getenv("WINDIAG_DATA_DIR")); env != "" {
		dirs = append(dirs, env)
	}
	if runtime.GOOS == "windows" {
		if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
			dirs = append(dirs, filepath.Join(localApp, "WinDiagCache"))
		}
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			dirs = append(dirs, filepath.Join(home, "AppData", "Local", "WinDiagCache"))
			dirs = append(dirs, filepath.Join(home, ".windiag"))
		}
	} else {
		if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
			dirs = append(dirs, filepath.Join(xdg, "windiag"))
		}
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			dirs = append(dirs, filepath.Join(home, ".cache", "windiag"))
		}
	}
	// Deduplicate
	seen := map[string]struct{}{}
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		clean := filepath.Clean(d)
		if _, ok := seen[clean]; ok {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	return out
}

// WipeLegacyData overwrites all files inside legacy cache dirs with random bytes and deletes the directories.
func WipeLegacyData() (int, error) {
	removedFiles := 0
	for _, dir := range LegacyCacheDirs() {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			if fi, err := d.Info(); err == nil && fi.Size() > 0 {
				overwriteRandom(p, fi.Size())
			}
			if err := os.Remove(p); err == nil {
				removedFiles++
			}
			return nil
		})
		_ = os.RemoveAll(dir)
	}
	return removedFiles, nil
}

func overwriteRandom(path string, size int64) {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return
	}
	defer f.Close()
	buf := make([]byte, 4096)
	remaining := size
	for remaining > 0 {
		chunk := int64(len(buf))
		if remaining < chunk {
			chunk = remaining
		}
		_, _ = rand.Read(buf[:chunk])
		if _, err := f.Write(buf[:chunk]); err != nil {
			break
		}
		remaining -= chunk
	}
	_ = f.Sync()
}
