package disguise

import (
	"fmt"
	"hash/fnv"
	"os"
	"strings"
)

var officeAliases = []string{
	"KB5044284-Update",
	"Office365-SyncSvc",
	"OneDrive-DeltaIdx",
	"Win32-SpoolerDiag",
	"EdgeWebView-Cache",
	"Defender-SigCheck",
	"Outlook-OSTVerify",
	"Teams-MediaCache",
	"DISM-StoreVerify",
	"NetAdapter-Probe",
	"GroupPolicy-Sync",
	"WinSearch-Indexer",
	"PrintMgmt-Queue",
	"CertStore-Audit",
	"DNSClient-Resolve",
	"WMI-HealthReport",
	"PowerCfg-Telemetry",
	"FontCache-Rebuild",
}

// MaskTitle returns either the custom alias, a deterministic office-style module name, or the real title.
func MaskTitle(bookURL, realName string, maskEnabled bool, customAliases map[string]string) string {
	if !maskEnabled {
		return realName
	}
	if customAliases != nil {
		if a, ok := customAliases[bookURL]; ok && strings.TrimSpace(a) != "" {
			return a
		}
		if a, ok := customAliases[realName]; ok && strings.TrimSpace(a) != "" {
			return a
		}
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(bookURL + "|" + realName))
	idx := int(h.Sum32()) % len(officeAliases)
	suffix := (h.Sum32() / uint32(len(officeAliases))) % 90
	return fmt.Sprintf("%s-%02d", officeAliases[idx], suffix+10)
}

// SetWindowTitle updates the terminal tab/window title via ANSI OSC 0.
func SetWindowTitle(title string) {
	if title == "" {
		return
	}
	// Sanitize control characters so OSC never breaks.
	clean := strings.ReplaceAll(title, "\x1b", "")
	clean = strings.ReplaceAll(clean, "\x07", "")
	_, _ = fmt.Fprintf(os.Stdout, "\x1b]0;%s\x07", clean)
}
