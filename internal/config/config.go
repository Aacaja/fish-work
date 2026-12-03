package config

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

const (
	DefaultServerURL   = "https://reader.acaja.vip"
	DefaultAPIPrefix   = "/reader3"
	DefaultBossKey     = "`"
	DefaultRestoreKey  = "ctrl+r"
	DefaultWindowTitle = "Administrator: Command Prompt - windiag --monitor"
)

// Config holds persisted user settings and disguised preferences.
type Config struct {
	ServerURL             string            `json:"server_url"`
	APIPrefix             string            `json:"api_prefix"`
	Username              string            `json:"username"`
	PasswordObf           string            `json:"credential_blob"`
	AccessToken           string            `json:"session_token"`
	SessionCookie         string            `json:"session_cookie"`
	BossKey               string            `json:"boss_key"`
	RestoreKey            string            `json:"restore_key"`
	AutoDisguiseBlur      bool              `json:"auto_disguise_blur"`
	AutoDisguiseIdleSec   int               `json:"auto_disguise_idle_sec"`
	DisguiseTheme         string            `json:"disguise_theme"`
	BossScene             string            `json:"boss_scene"`
	WindowTitle           string            `json:"window_title"`
	ScrollStep            int               `json:"scroll_step"`
	ContentWidth          int               `json:"content_width"`
	CompactLines          int               `json:"compact_lines"`
	AutoScrollSec         int               `json:"auto_scroll_sec"`
	MaskBookTitles        bool              `json:"mask_book_titles"`
	ApplyReplaceRules     bool              `json:"apply_replace_rules"`
	SyncIntervalSec       int               `json:"sync_interval_sec"`
	LocalCacheMaxChapters int               `json:"local_cache_max_chapters"`
	LowColorMode          bool              `json:"low_color_mode"`
	LastBookURL           string            `json:"last_book_url"`
	BookAliases           map[string]string `json:"book_aliases,omitempty"`
	DocPath               string            `json:"doc_path,omitempty"`
	DocMode               bool              `json:"doc_mode"`
	DocBoxStyle           string            `json:"doc_box_style"`
	DocBoxPos             string            `json:"doc_box_pos"`
	DocBoxLines           int               `json:"doc_box_lines"`
}

// DefaultConfig returns sensible stealth-first defaults tailored for office command line usage.
func DefaultConfig() *Config {
	return &Config{
		ServerURL:             DefaultServerURL,
		APIPrefix:             DefaultAPIPrefix,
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
		LocalCacheMaxChapters: 120,
		LowColorMode:          false,
		BookAliases:           map[string]string{},
		DocBoxStyle:           "quote",
		DocBoxPos:             "bottom",
		DocBoxLines:           5,
	}
}

// DataDir returns the stealth directory for configuration and encrypted local caches.
func DataDir(override string) (string, error) {
	if override != "" {
		return override, os.MkdirAll(override, 0o700)
	}
	if env := os.Getenv("WINDIAG_DATA_DIR"); env != "" {
		return env, os.MkdirAll(env, 0o700)
	}

	var base string
	if runtime.GOOS == "windows" {
		base = os.Getenv("LOCALAPPDATA")
		if base == "" {
			if home, err := os.UserHomeDir(); err == nil {
				base = filepath.Join(home, "AppData", "Local")
			}
		}
		base = filepath.Join(base, "WinDiagCache")
	} else {
		if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
			base = filepath.Join(xdg, "windiag")
		} else if home, err := os.UserHomeDir(); err == nil {
			base = filepath.Join(home, ".cache", "windiag")
		} else {
			base = ".windiag"
		}
	}

	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", err
	}
	return base, nil
}

// ConfigPath returns the config JSON file path inside dataDir.
func ConfigPath(dataDir string) string {
	return filepath.Join(dataDir, "telemetry.json")
}

// Load reads Config from dataDir or returns defaults if not yet initialized.
func Load(dataDir string) (*Config, error) {
	cfg := DefaultConfig()
	path := ConfigPath(dataDir)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(raw, cfg); err != nil {
		return DefaultConfig(), err
	}
	cfg.normalize()
	return cfg, nil
}

// Save writes Config atomically to disk.
func (c *Config) Save(dataDir string) error {
	c.normalize()
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := ConfigPath(dataDir) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, ConfigPath(dataDir))
}

func (c *Config) normalize() {
	if c.ServerURL == "" {
		c.ServerURL = DefaultServerURL
	}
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
		c.LocalCacheMaxChapters = 120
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

var obfKey = []byte("windiag-telemetry-v1-salt-91ff")

// SetPassword obfuscates and stores the password locally so it isn't plaintext on disk.
func (c *Config) SetPassword(plain string) {
	if plain == "" {
		c.PasswordObf = ""
		return
	}
	c.PasswordObf = ObfuscateString(plain)
}

// Password decodes the stored obfuscated password.
func (c *Config) Password() string {
	if c.PasswordObf == "" {
		return ""
	}
	return DeobfuscateString(c.PasswordObf)
}

// ObfuscateBytes XOR-obfuscates bytes with a repeating key.
func ObfuscateBytes(in []byte) []byte {
	out := make([]byte, len(in))
	for i, b := range in {
		out[i] = b ^ obfKey[i%len(obfKey)] ^ byte((i*31)&0xff)
	}
	return out
}

// ObfuscateString encodes a string into an obfuscated base64 blob.
func ObfuscateString(plain string) string {
	return base64.StdEncoding.EncodeToString(ObfuscateBytes([]byte(plain)))
}

// DeobfuscateString decodes an obfuscated base64 blob back into plaintext.
func DeobfuscateString(encoded string) string {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return ""
	}
	return string(ObfuscateBytes(raw))
}
