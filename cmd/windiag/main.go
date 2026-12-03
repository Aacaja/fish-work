package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Aacaja/fish-work/internal/config"
	"github.com/Aacaja/fish-work/internal/disguise"
	"github.com/Aacaja/fish-work/internal/tui"
	tea "github.com/charmbracelet/bubbletea"
)

var version = "1.2.1"

func main() {
	initPlatformConsole()

	serverFlag := flag.String("server", "", "Override Reader3 server URL (default: https://reader.acaja.vip)")
	themeFlag := flag.String("theme", "", "Disguise theme: office-cmd | log-tail | code-comment | build-output | man-page")
	bossSceneFlag := flag.String("boss-scene", "", "Boss screen scene: office-diag | sys-monitor | build-log | git-shell")
	bossKeyFlag := flag.String("boss-key", "", "Override boss key (default: `)")
	titleFlag := flag.String("title", "", "Override disguised terminal window title")
	dataDirFlag := flag.String("data-dir", "", "Override config/cache storage directory")
	lowColorFlag := flag.Bool("low-color", false, "Force classic CMD 16-color safe palette")
	noMouseFlag := flag.Bool("no-mouse", false, "Disable VT mouse tracking (lets VS Code terminal map wheel to arrows)")
	docFlag := flag.String("doc", "", "Open a local Markdown file or project docs folder with embedded novel box")
	docStyleFlag := flag.String("doc-style", "", "Embedded box style in --doc mode: quote | code | box")
	docLinesFlag := flag.Int("doc-lines", 0, "Embedded novel box height in lines in --doc mode (default: 5)")
	demoFlag := flag.Bool("demo", false, "Launch offline demo mode to preview disguise skins & boss screens")
	verFlag := flag.Bool("version", false, "Print version")
	flag.Parse()

	if *verFlag {
		fmt.Printf("windiag %s\n", version)
		return
	}

	dataDir, err := config.DataDir(*dataDirFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "init data dir failed: %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.Load(dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config failed: %v\n", err)
		os.Exit(1)
	}

	if *serverFlag != "" {
		cfg.ServerURL = *serverFlag
	}
	if *themeFlag != "" {
		cfg.DisguiseTheme = *themeFlag
	}
	if *bossSceneFlag != "" {
		cfg.BossScene = *bossSceneFlag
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

	model := tui.NewAppModel(cfg, dataDir, *demoFlag)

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

	// Keep a harmless title after clean exit
	disguise.SetWindowTitle("Command Prompt")
}
