package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWipeLegacyData(t *testing.T) {
	legacyDir := filepath.Join(t.TempDir(), "WinDiagCache")
	blobsDir := filepath.Join(legacyDir, "blobs")
	if err := os.MkdirAll(blobsDir, 0o700); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	_ = os.WriteFile(filepath.Join(legacyDir, "telemetry.json"), []byte(`{"server_url":"x"}`), 0o600)
	_ = os.WriteFile(filepath.Join(blobsDir, "blob_123.dat"), []byte("cached-bytes"), 0o600)

	t.Setenv("WINDIAG_DATA_DIR", legacyDir)

	removed, err := WipeLegacyData()
	if err != nil {
		t.Fatalf("WipeLegacyData failed: %v", err)
	}
	if removed != 2 {
		t.Fatalf("expected 2 files removed, got %d", removed)
	}
	if _, err := os.Stat(legacyDir); !os.IsNotExist(err) {
		t.Fatalf("expected legacyDir to be completely deleted")
	}
}
