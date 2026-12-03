package main

import (
	"flag"
	"fmt"
	"os"

	"windiag/internal/config"
	"windiag/internal/disguise"
	"windiag/internal/tui"
	tea "github.com/charmbracelet/bubbletea"
)

var version = "1.3.0"

func main() {
	initPlatformConsole()

	serverFlag := flag.String("server", "", "Remote sync endpoint URL")
	endpointFlag := flag.String("endpoint", "", "Alias for --server")
	themeFlag := flag.String("theme", "", "Stream style: office-cmd | log-tail | code-comment | build-output | man-page")
	sceneFlag := flag.String("scene", "", "Standby screen: office-diag | sys-monitor | build-log | git-shell")
	bossSceneFlag := flag.String("boss-scene", "", "Alias for --scene")
	keyFlag := flag.String("standby-key", "", "Standby toggle key (default: `)")
	bossKeyFlag := flag.String("boss-key", "", "Alias for --standby-key")
	titleFlag := flag.String("title", "", "Terminal window title")
	lowColorFlag := flag.Bool("low-color", false, "Force classic CMD 16-color safe palette")
	noMouseFlag := flag.Bool("no-mouse", false, "Disable VT mouse tracking")
	docFlag := flag.String("doc", "", "Open a local Markdown file or project docs folder")
	docStyleFlag := flag.String("doc-style", "", "Embedded panel style in --doc mode: quote | code | box")
	docLinesFlag := flag.Int("doc-lines", 0, "Embedded panel height in lines in --doc mode (default: 5)")
	wipeFlag := flag.Bool("wipe", false, "Securely overwrite and remove any legacy cache directory from older versions")
	verFlag := flag.Bool("version", false, "Print version")
	flag.Parse()

	if *verFlag {
		fmt.Printf("windiag %s\n", version)
		return
	}

	if *wipeFlag {
		n, err := config.WipeLegacyData()
		if err != nil {
			fmt.Fprintf(os.Stderr, "cleanup failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("cleanup complete (%d files securely removed)\n", n)
		return
	}

	cfg := config.DefaultConfig()
	if *serverFlag != "" {
		cfg.ServerURL = *serverFlag
	}
	if *endpointFlag != "" {
		cfg.ServerURL = *endpointFlag
	}
	if *themeFlag != "" {
		cfg.DisguiseTheme = *themeFlag
	}
	if *sceneFlag != "" {
		cfg.BossScene = *sceneFlag
	}
	if *bossSceneFlag != "" {
		cfg.BossScene = *bossSceneFlag
	}
	if *keyFlag != "" {
		cfg.BossKey = *keyFlag
	}
	if *bossKeyFlag != "" {
		cfg.BossKey = *bossKeyFlag
	}
	if *titleFlag != "" {
		cfg.WindowTitle = *titleFlag
	}
	if *lowColorFlag {
		cfg.LowColorMode = true
	}
	if *docFlag != "" {
		cfg.DocPath = *docFlag
		cfg.DocMode = true
	}
	if *docStyleFlag != "" {
		cfg.DocBoxStyle = *docStyleFlag
	}
	if *docLinesFlag > 0 {
		cfg.DocBoxLines = *docLinesFlag
	}
	cfg.Normalize()

	model := tui.NewAppModel(cfg)

	opts := []tea.ProgramOption{
		tea.WithAltScreen(),
		tea.WithReportFocus(),
	}
	if !*noMouseFlag {
		opts = append(opts, tea.WithMouseCellMotion())
	}

	p := tea.NewProgram(model, opts...)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "runtime error: %v\n", err)
		os.Exit(1)
	}

	disguise.SetWindowTitle("Command Prompt")
}
