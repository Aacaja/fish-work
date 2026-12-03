package disguise

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"windiag/internal/reader"
	"github.com/charmbracelet/lipgloss"
)

// BossSceneID identifies a boss-key emergency disguise screen.
type BossSceneID string

const (
	SceneOfficeDiag BossSceneID = "office-diag"
	SceneSysMonitor BossSceneID = "sys-monitor"
	SceneBuildLog   BossSceneID = "build-log"
	SceneGitShell   BossSceneID = "git-shell"
)

// AllBossScenes lists all available boss scenes in cycle order.
var AllBossScenes = []BossSceneID{
	SceneOfficeDiag,
	SceneSysMonitor,
	SceneBuildLog,
	SceneGitShell,
}

// BossSceneLabel returns a neutral technical label.
func BossSceneLabel(id BossSceneID) string {
	switch id {
	case SceneOfficeDiag:
		return "office-diag (System Health Log - default)"
	case SceneSysMonitor:
		return "sys-monitor (Process Resource Monitor)"
	case SceneBuildLog:
		return "build-log (Build & Test Output)"
	case SceneGitShell:
		return "git-shell (Workspace Shell Snapshot)"
	default:
		return string(id)
	}
}

// NextBossScene cycles to the next boss screen scene.
func NextBossScene(cur string) BossSceneID {
	for i, s := range AllBossScenes {
		if string(s) == cur {
			return AllBossScenes[(i+1)%len(AllBossScenes)]
		}
	}
	return SceneOfficeDiag
}

// BossState holds the live animated state for the active boss screen.
type BossState struct {
	Scene      BossSceneID
	TickCount  int
	OfficeLogs []string
	BuildLogs  []string
	ShellInput string
	rng        *rand.Rand
}

var officeDiagTemplates = []string{
	"[OK  ] Windows Update Catalog signature verified (KB5044284)",
	"[INFO] OneDrive Sync Engine: 0 conflicts, delta queue flushed (12ms)",
	"[INFO] Group Policy User Configuration refreshed successfully",
	"[OK  ] DNS Client resolver cache check passed (corp-dc01.local)",
	"[INFO] DISM Component Store health check: No corruption detected",
	"[OK  ] Windows Defender Antimalware definitions up to date (v1.421.88.0)",
	"[INFO] Outlook Offline Data (.ost) integrity check: 100%% clean",
	"[OK  ] Print Spooler service running normally (0 queued jobs)",
	"[INFO] SharePoint local index sync heartbeat acknowledged (200 OK)",
	"[OK  ] Network Adapter Ethernet0 link speed: 1000 Mbps Full Duplex",
	"[INFO] Certificate Store root trust list verified (42 entries)",
	"[OK  ] Windows Search Indexer idle, catalog size 418.2 MB",
	"[INFO] Edge WebView2 Runtime update channel checked: current",
	"[OK  ] PowerCfg balanced enterprise policy active",
	"[INFO] SMBv3 file share keep-alive probe: latency 2.4ms",
	"[OK  ] Telemetry buffer flush completed (0 warnings, 0 errors)",
}

var buildLogTemplates = []string{
	"[build] Compiling module core/auth/session.ts ... done (84ms)",
	"[test ] PASS src/services/report.spec.ts (14 tests, 0 failed)",
	"[build] Bundling shared assets -> dist/vendor.chunk.js (241 kB)",
	"[lint ] Checked 68 files in 0.42s — no issues found",
	"[test ] PASS src/utils/formatter.spec.ts (9 tests, 0 failed)",
	"[build] Generating TypeScript declarations ... ok",
	"[cache] Incremental build cache hit ratio: 94.2%%",
	"[watch] Waiting for file changes... (memory: 148 MB)",
}

var fakePromptResponses = []string{
	"Pinging corp-gateway.local [10.20.0.1] with 32 bytes of data: Reply time=2ms TTL=64",
	"Updating policy... Computer Policy update has completed successfully.",
	"No pending Windows updates found. System health status: Healthy.",
	"Active Connections: TCP 10.20.14.88:52411 -> 10.20.0.10:443 ESTABLISHED",
	"Volume in drive C is Windows_OS — 148,294,112,256 bytes free",
}

// NewBossState initializes a realistic boss screen state with pre-populated lines.
func NewBossState(scene BossSceneID) *BossState {
	if scene == "" {
		scene = SceneOfficeDiag
	}
	st := &BossState{
		Scene: scene,
		rng:   rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	now := time.Now().Add(-40 * time.Second)
	for i := 0; i < 12; i++ {
		ts := now.Add(time.Duration(i*3) * time.Second).Format("2006-01-02 15:04:05")
		msg := officeDiagTemplates[i%len(officeDiagTemplates)]
		st.OfficeLogs = append(st.OfficeLogs, fmt.Sprintf("%s %s", ts, strings.ReplaceAll(msg, "%%", "%")))
	}
	for i := 0; i < 10; i++ {
		ts := now.Add(time.Duration(i*3) * time.Second).Format("15:04:05")
		msg := buildLogTemplates[i%len(buildLogTemplates)]
		st.BuildLogs = append(st.BuildLogs, fmt.Sprintf("[%s] %s", ts, strings.ReplaceAll(msg, "%%", "%")))
	}
	return st
}

// Tick advances dynamic boss scenes so they look genuinely alive.
func (b *BossState) Tick() {
	b.TickCount++
	tsFull := time.Now().Format("2006-01-02 15:04:05")
	tsShort := time.Now().Format("15:04:05")

	msg := officeDiagTemplates[b.rng.Intn(len(officeDiagTemplates))]
	b.OfficeLogs = append(b.OfficeLogs, fmt.Sprintf("%s %s", tsFull, strings.ReplaceAll(msg, "%%", "%")))
	if len(b.OfficeLogs) > 80 {
		b.OfficeLogs = b.OfficeLogs[len(b.OfficeLogs)-80:]
	}

	bmsg := buildLogTemplates[b.rng.Intn(len(buildLogTemplates))]
	b.BuildLogs = append(b.BuildLogs, fmt.Sprintf("[%s] %s", tsShort, strings.ReplaceAll(bmsg, "%%", "%")))
	if len(b.BuildLogs) > 80 {
		b.BuildLogs = b.BuildLogs[len(b.BuildLogs)-80:]
	}
}

// SubmitFakeCommand lets the user press Enter while someone watches to produce realistic CLI output.
func (b *BossState) SubmitFakeCommand() {
	cmd := strings.TrimSpace(b.ShellInput)
	b.ShellInput = ""
	ts := time.Now().Format("2006-01-02 15:04:05")
	if cmd != "" {
		b.OfficeLogs = append(b.OfficeLogs, fmt.Sprintf("C:\\Users\\Admin> %s", cmd))
	}
	reply := fakePromptResponses[b.rng.Intn(len(fakePromptResponses))]
	b.OfficeLogs = append(b.OfficeLogs, fmt.Sprintf("%s [EXEC] %s", ts, reply))
	if len(b.OfficeLogs) > 80 {
		b.OfficeLogs = b.OfficeLogs[len(b.OfficeLogs)-80:]
	}
}

// Render draws the active boss disguise screen filling the terminal cleanly.
func (b *BossState) Render(width, height int, lowColor bool) string {
	if width < 20 {
		width = 80
	}
	if height < 6 {
		height = 24
	}
	switch b.Scene {
	case SceneSysMonitor:
		return b.renderSysMonitor(width, height, lowColor)
	case SceneBuildLog:
		return b.renderBuildLog(width, height, lowColor)
	case SceneGitShell:
		return b.renderGitShell(width, height, lowColor)
	default:
		return b.renderOfficeDiag(width, height, lowColor)
	}
}

func (b *BossState) renderOfficeDiag(width, height int, lowColor bool) string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	normal := lipgloss.NewStyle().Foreground(lipgloss.Color("251"))
	okStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("108"))
	if lowColor {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		normal = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		okStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	}

	var out []string
	out = append(out, dim.Render(reader.TruncateWidth("Microsoft Windows [Version 10.0.22631.4460]", width)))
	out = append(out, dim.Render(reader.TruncateWidth("(c) Microsoft Corporation. All rights reserved.", width)))
	out = append(out, "")
	out = append(out, normal.Render(reader.TruncateWidth("C:\\Users\\Admin> windiag.exe --office-sync --health-watch", width)))

	avail := height - 6
	if avail < 2 {
		avail = 2
	}
	start := 0
	if len(b.OfficeLogs) > avail {
		start = len(b.OfficeLogs) - avail
	}
	for _, ln := range b.OfficeLogs[start:] {
		trunc := reader.TruncateWidth(ln, width)
		if strings.Contains(ln, "[OK  ]") {
			out = append(out, okStyle.Render(trunc))
		} else {
			out = append(out, normal.Render(trunc))
		}
	}

	for len(out) < height-2 {
		out = append(out, "")
	}
	prompt := fmt.Sprintf("C:\\Users\\Admin> %s_", b.ShellInput)
	out = append(out, normal.Render(reader.TruncateWidth(prompt, width)))
	return strings.Join(out, "\n")
}

func (b *BossState) renderSysMonitor(width, height int, lowColor bool) string {
	headerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Bold(true)
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	normal := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	if lowColor {
		headerStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		normal = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
	}

	cpuTotal := 11.2 + float64((b.TickCount*7)%19)*0.4
	memPct := 54.6 + float64((b.TickCount*3)%9)*0.2

	var out []string
	out = append(out, headerStyle.Render(reader.TruncateWidth(
		fmt.Sprintf("Windows System Resource Monitor  |  Host: WORKSTATION-04  |  %s", time.Now().Format("15:04:05")), width)))
	out = append(out, dim.Render(reader.TruncateWidth(
		fmt.Sprintf("CPU: %4.1f%%   MEM: %4.1f%% (8.7 / 16.0 GB)   DISK: 2.1 MB/s   NET: 148 KB/s", cpuTotal, memPct), width)))
	out = append(out, RenderDivider(width, lowColor))
	out = append(out, headerStyle.Render(reader.TruncateWidth(
		fmt.Sprintf("%-6s %-22s %-8s %-10s %-10s %s", "PID", "IMAGE NAME", "CPU%", "MEM(MB)", "STATUS", "DESCRIPTION"), width)))

	procs := []struct {
		pid  int
		name string
		cpu  float64
		mem  int
		desc string
	}{
		{4120, "OUTLOOK.EXE", 1.8, 412, "Microsoft Outlook Desktop"},
		{6288, "EXCEL.EXE", 0.9, 328, "Microsoft Excel Workbook"},
		{3912, "Teams.exe", 2.4, 584, "Microsoft Teams Client"},
		{1844, "OneDrive.exe", 0.6, 146, "OneDrive Cloud Sync"},
		{2104, "MsMpEng.exe", 1.1, 265, "Antimalware Service Executable"},
		{1028, "svchost.exe", 0.4, 92, "Host Process for Windows Services"},
		{5512, "SearchIndexer.exe", 0.7, 118, "Microsoft Windows Search Indexer"},
		{2980, "explorer.exe", 0.5, 164, "Windows Explorer Shell"},
		{7104, "msedgewebview2.exe", 1.2, 214, "Microsoft Edge WebView2"},
		{882, "spoolsv.exe", 0.1, 34, "Spooler SubSystem App"},
	}

	for i, p := range procs {
		if len(out) >= height-2 {
			break
		}
		jitter := float64(((b.TickCount + i*5) % 9) - 4) * 0.1
		cpu := p.cpu + jitter
		if cpu < 0.1 {
			cpu = 0.1
		}
		mem := p.mem + ((b.TickCount + i) % 5) - 2
		row := fmt.Sprintf("%-6d %-22s %5.1f%%   %-10d %-10s %s", p.pid, p.name, cpu, mem, "Running", p.desc)
		out = append(out, normal.Render(reader.TruncateWidth(row, width)))
	}

	for len(out) < height-1 {
		out = append(out, "")
	}
	out = append(out, dim.Render(reader.TruncateWidth("Refresh interval: 2.5s | Mode: Read-Only Telemetry", width)))
	return strings.Join(out, "\n")
}

func (b *BossState) renderBuildLog(width, height int, lowColor bool) string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	normal := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	pass := lipgloss.NewStyle().Foreground(lipgloss.Color("108"))
	if lowColor {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		normal = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		pass = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	}

	var out []string
	out = append(out, dim.Render(reader.TruncateWidth("C:\\Workspace\\enterprise-portal> npm run build:watch", width)))
	out = append(out, RenderDivider(width, lowColor))
	avail := height - 4
	if avail < 2 {
		avail = 2
	}
	start := 0
	if len(b.BuildLogs) > avail {
		start = len(b.BuildLogs) - avail
	}
	for _, ln := range b.BuildLogs[start:] {
		trunc := reader.TruncateWidth(ln, width)
		if strings.Contains(ln, "PASS") {
			out = append(out, pass.Render(trunc))
		} else {
			out = append(out, normal.Render(trunc))
		}
	}
	return strings.Join(out, "\n")
}

func (b *BossState) renderGitShell(width, height int, lowColor bool) string {
	normal := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	if lowColor {
		normal = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	}

	lines := []string{
		"Microsoft Windows [Version 10.0.22631.4460]",
		"(c) Microsoft Corporation. All rights reserved.",
		"",
		"C:\\Users\\Admin\\Documents\\Q4-Reports> dir /b",
		"2026_Budget_Summary_v3.xlsx",
		"Department_KPI_Review.docx",
		"Monthly_Sync_Notes.md",
		"Quarterly_Checklist.pdf",
		"",
		"C:\\Users\\Admin\\Documents\\Q4-Reports> ping -n 2 10.20.0.1",
		"Pinging 10.20.0.1 with 32 bytes of data:",
		"Reply from 10.20.0.1: bytes=32 time=2ms TTL=64",
		"Reply from 10.20.0.1: bytes=32 time=1ms TTL=64",
		"Packets: Sent = 2, Received = 2, Lost = 0 (0% loss)",
		"",
		fmt.Sprintf("C:\\Users\\Admin\\Documents\\Q4-Reports> %s_", b.ShellInput),
	}

	var out []string
	for i, ln := range lines {
		if i >= height-1 {
			break
		}
		if i < 2 {
			out = append(out, dim.Render(reader.TruncateWidth(ln, width)))
		} else {
			out = append(out, normal.Render(reader.TruncateWidth(ln, width)))
		}
	}
	return strings.Join(out, "\n")
}
