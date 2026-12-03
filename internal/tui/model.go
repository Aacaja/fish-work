package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Aacaja/fish-work/internal/api"
	"github.com/Aacaja/fish-work/internal/config"
	"github.com/Aacaja/fish-work/internal/disguise"
	"github.com/Aacaja/fish-work/internal/markdown"
	"github.com/Aacaja/fish-work/internal/reader"
	syncmgr "github.com/Aacaja/fish-work/internal/sync"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// AppModel is the root Bubble Tea model orchestrating all views, disguise, and Reader3 sync.
type AppModel struct {
	cfg      *config.Config
	dataDir  string
	client   *api.Client
	cache    *syncmgr.ChapterCache
	progress *syncmgr.ProgressManager
	demoMode bool

	width  int
	height int

	view     viewMode
	prevView viewMode

	// Stealth & Boss mode
	bossMode      bool
	boss          *disguise.BossState
	lastBossPress time.Time
	lastActivity  time.Time
	showHelp      bool
	statusMsg     string
	statusIsErr   bool

	// Login state
	loginInputs []textinput.Model
	loginFocus  int
	loginBusy   bool
	loginErr    string

	// Shelf state
	books        []api.Book
	groups       []api.BookGroup
	replaceRules []reader.CompiledRule
	activeGroup  int64 // 0 = all
	shelfCursor  int
	shelfFilter  textinput.Model
	filtering    bool
	shelfLoading bool

	// Active reading state
	currentBook    api.Book
	chapters       []api.Chapter
	chapterIndex   int
	rawChapterText string
	wrappedLines   []reader.WrappedLine
	totalRunes     int
	lineOffset     int
	pendingCharPos int
	chapterLoading bool
	syncState      string // "OK", "SYNC", "LOCAL", "ERR"
	progressDirty  bool
	lastEditAt     time.Time
	autoScrollOn   bool
	sessionStart   time.Time

	// Catalog state
	catalogCursor int
	catalogFilter textinput.Model
	catalogTyping bool

	// Global Search (SSE) state
	searchInput     textinput.Model
	searchTyping    bool
	searchResults   []api.Book
	searchCursor    int
	searchBusy      bool
	searchLastIdx   int
	searchPage      int
	searchIsEnd     bool
	searchSessionID int
	searchCancel    context.CancelFunc
	searchStreamCh  chan sseSearchBatchMsg

	// Source Switcher (SSE) state
	sourceResults   []api.Book
	sourceCursor    int
	sourceBusy      bool
	sourceLastIdx   int
	sourceIsEnd     bool
	sourceSessionID int
	sourceCancel    context.CancelFunc
	sourceStreamCh  chan sseSourceBatchMsg

	// Bookmarks & In-Book Search state
	bookmarks        []api.Bookmark
	bookmarkCursor   int
	bookmarksLoading bool
	bookSearchInput  textinput.Model
	bookSearchTyping bool
	bookSearchHits   []api.ContentSearchHit
	bookSearchCursor int
	bookSearchLast   int
	bookSearchBusy   bool

	// Settings state
	settingsCursor int

	// Markdown Doc-Embed state
	docFiles        []string
	docFileIdx      int
	doc             *markdown.Document
	docScroll       int
	docFocusMD      bool
	docRawMode      bool
	docBossShowFake bool
	docPickerCursor int
	docPathInput    textinput.Model
	docPathTyping   bool
}

// NewAppModel constructs the TUI application model.
func NewAppModel(cfg *config.Config, dataDir string, demoMode bool) *AppModel {
	client := api.NewClient(cfg.ServerURL, cfg.APIPrefix)
	client.SetCredentials(cfg.Username, cfg.Password(), cfg.AccessToken, cfg.SessionCookie)

	m := &AppModel{
		cfg:            cfg,
		dataDir:        dataDir,
		client:         client,
		cache:          syncmgr.NewChapterCache(dataDir, cfg.LocalCacheMaxChapters),
		progress:       syncmgr.NewProgressManager(dataDir),
		demoMode:       demoMode,
		width:          100,
		height:         30,
		view:           viewLogin,
		boss:           disguise.NewBossState(disguise.BossSceneID(cfg.BossScene)),
		lastActivity:   time.Now(),
		syncState:      "OK",
		sessionStart:   time.Now(),
		searchPage:     1,
		searchLastIdx:  -1,
		sourceLastIdx:  -1,
		bookSearchLast: -1,
	}

	m.initInputs()
	if cfg.DocPath != "" {
		if err := m.LoadDocTarget(cfg.DocPath); err != nil {
			m.ensureFallbackDoc()
			m.statusMsg = "doc fallback: " + err.Error()
		}
	} else if cfg.DocMode {
		m.ensureFallbackDoc()
	}

	if demoMode {
		m.view = viewShelf
		m.books = demoBooks()
		m.groups = demoGroups()
		if m.statusMsg == "" {
			m.statusMsg = "DEMO MODE"
		}
	} else if cfg.AccessToken != "" || (cfg.Username != "" && cfg.Password() != "") {
		m.view = viewShelf
		m.shelfLoading = true
	}
	return m
}

func (m *AppModel) initInputs() {
	serverIn := textinput.New()
	serverIn.Placeholder = "https://reader.acaja.vip"
	serverIn.SetValue(m.cfg.ServerURL)
	serverIn.CharLimit = 200
	serverIn.Width = 44

	userIn := textinput.New()
	userIn.Placeholder = "username"
	userIn.SetValue(m.cfg.Username)
	userIn.CharLimit = 100
	userIn.Width = 44

	passIn := textinput.New()
	passIn.Placeholder = "password"
	passIn.SetValue(m.cfg.Password())
	passIn.EchoMode = textinput.EchoPassword
	passIn.EchoCharacter = '*'
	passIn.CharLimit = 128
	passIn.Width = 44

	m.loginInputs = []textinput.Model{serverIn, userIn, passIn}
	if m.cfg.Username != "" && m.cfg.Password() == "" {
		m.loginFocus = 2
	} else if m.cfg.Username == "" {
		m.loginFocus = 1
	} else {
		m.loginFocus = 1
	}
	m.loginInputs[m.loginFocus].Focus()

	m.shelfFilter = textinput.New()
	m.shelfFilter.Placeholder = "filter..."
	m.shelfFilter.Width = 30

	m.catalogFilter = textinput.New()
	m.catalogFilter.Placeholder = "jump chapter..."
	m.catalogFilter.Width = 30

	m.searchInput = textinput.New()
	m.searchInput.Placeholder = "search keyword..."
	m.searchInput.Width = 36

	m.bookSearchInput = textinput.New()
	m.bookSearchInput.Placeholder = "search in current book..."
	m.bookSearchInput.Width = 36

	m.docPathInput = textinput.New()
	m.docPathInput.Placeholder = "./README.md or ./docs"
	m.docPathInput.SetValue(m.cfg.DocPath)
	m.docPathInput.CharLimit = 260
	m.docPathInput.Width = 48
}

func (m *AppModel) Init() tea.Cmd {
	disguise.SetWindowTitle(m.cfg.WindowTitle)
	cmds := []tea.Cmd{
		scheduleBossTick(),
		scheduleIdleTick(),
		scheduleSyncCheckTick(),
	}
	if !m.demoMode {
		if m.view == viewShelf {
			cmds = append(cmds, m.cmdLoadShelf(false))
		} else {
			cmds = append(cmds, m.cmdCheckServer())
		}
	}
	return tea.Batch(cmds...)
}

func scheduleBossTick() tea.Cmd {
	return tea.Tick(2500*time.Millisecond, func(time.Time) tea.Msg { return tickBossMsg{} })
}

func scheduleIdleTick() tea.Cmd {
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return tickIdleMsg{} })
}

func scheduleSyncCheckTick() tea.Cmd {
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg { return tickSyncCheckMsg{} })
}

func scheduleAutoScrollTick(sec int) tea.Cmd {
	if sec <= 0 {
		sec = 4
	}
	return tea.Tick(time.Duration(sec)*time.Second, func(time.Time) tea.Msg { return tickAutoScrollMsg{} })
}

func (m *AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.doc != nil {
			m.doc.Render(max(m.width-2, 24), m.cfg.LowColorMode, m.docRawMode)
		}
		if m.view == viewReader && m.rawChapterText != "" {
			m.relayoutKeepingPos()
		}
		return m, nil

	case tea.BlurMsg:
		// Terminal lost focus (Alt+Tab or mouse click away) -> instant auto-disguise!
		if m.cfg.AutoDisguiseBlur && !m.bossMode {
			return m, m.enterBossMode()
		}
		return m, nil

	case tea.FocusMsg:
		return m, nil

	case tickBossMsg:
		if m.bossMode {
			m.boss.Tick()
		}
		return m, scheduleBossTick()

	case tickIdleMsg:
		if !m.bossMode && m.cfg.AutoDisguiseIdleSec > 0 && m.view != viewLogin {
			if time.Since(m.lastActivity) >= time.Duration(m.cfg.AutoDisguiseIdleSec)*time.Second {
				return m, tea.Batch(m.enterBossMode(), scheduleIdleTick())
			}
		}
		return m, scheduleIdleTick()

	case tickSyncCheckMsg:
		var cmds []tea.Cmd
		cmds = append(cmds, scheduleSyncCheckTick())
		if m.progressDirty && !m.demoMode && m.currentBook.BookURL != "" {
			if time.Since(m.lastEditAt) >= time.Duration(m.cfg.SyncIntervalSec)*time.Second {
				m.progressDirty = false
				m.syncState = "SYNC"
				cmds = append(cmds, m.cmdSyncProgress())
			}
		}
		return m, tea.Batch(cmds...)

	case tickAutoScrollMsg:
		if m.autoScrollOn && !m.bossMode && m.view == viewReader {
			cmd := m.scrollDown(1)
			return m, tea.Batch(cmd, scheduleAutoScrollTick(m.cfg.AutoScrollSec))
		}
		return m, nil

	case tea.MouseMsg:
		m.lastActivity = time.Now()
		return m.handleMouseMsg(msg)

	case tea.KeyMsg:
		m.lastActivity = time.Now()
		// Normalize Chinese IME punctuation (e.g. 、-> /, · -> `, ？-> ?) when not typing text
		if !m.isTypingInput() {
			msg = normalizeShortcutKeyMsg(msg)
		}
		keyStr := msg.String()

		// Emergency zero-trace exit from ANY screen (syncs progress in background best-effort & exits alt screen)
		if keyStr == "ctrl+x" || keyStr == "ctrl+c" {
			m.flushProgressSyncBestEffort()
			return m, tea.Quit
		}

		// Boss mode handling
		if m.bossMode {
			return m.updateBossMode(msg)
		}

		// Instant 1-key Boss Key from ANY view (works in both EN and CN IME)!
		if m.isBossKey(keyStr) {
			return m, m.enterBossMode()
		}

		if m.showHelp {
			if keyStr == "?" || keyStr == "esc" || keyStr == "q" {
				m.showHelp = false
			}
			return m, nil
		}

		switch m.view {
		case viewLogin:
			return m.updateLogin(msg)
		case viewShelf:
			return m.updateShelf(msg)
		case viewReader:
			return m.updateReader(msg)
		case viewCatalog:
			return m.updateCatalog(msg)
		case viewSearch:
			return m.updateSearch(msg)
		case viewSources:
			return m.updateSources(msg)
		case viewBookmarks:
			return m.updateBookmarks(msg)
		case viewBookSearch:
			return m.updateBookSearch(msg)
		case viewSettings:
			return m.updateSettings(msg)
		case viewDocPicker:
			return m.updateDocPicker(msg)
		}

	// Async responses
	case userInfoMsg:
		if msg.err != nil {
			m.loginErr = "server check: " + msg.err.Error()
		} else if msg.info != nil && !msg.info.Secure {
			// Single-user open server, go straight to shelf
			m.view = viewShelf
			m.shelfLoading = true
			return m, m.cmdLoadShelf(false)
		}
		return m, nil

	case loginResultMsg:
		m.loginBusy = false
		if msg.err != nil {
			m.loginErr = msg.err.Error()
			return m, nil
		}
		m.loginErr = ""
		m.cfg.ServerURL = strings.TrimSpace(m.loginInputs[0].Value())
		m.cfg.Username = strings.TrimSpace(m.loginInputs[1].Value())
		m.cfg.SetPassword(m.loginInputs[2].Value())
		m.cfg.AccessToken = m.client.AccessToken()
		m.cfg.SessionCookie = m.client.SessionCookie()
		_ = m.cfg.Save(m.dataDir)
		m.view = viewShelf
		m.shelfLoading = true
		m.setStatus("auth ok", false)
		return m, m.cmdLoadShelf(false)

	case shelfLoadedMsg:
		m.shelfLoading = false
		if msg.err != nil {
			if errors.Is(msg.err, api.ErrUnauthorized) {
				m.view = viewLogin
				m.loginErr = "session expired, please sign in"
				return m, nil
			}
			m.setStatus("sync failed: "+msg.err.Error(), true)
			return m, nil
		}
		m.books = msg.books
		if len(msg.groups) > 0 {
			m.groups = msg.groups
		}
		if len(msg.rules) > 0 {
			m.replaceRules = reader.CompileRules(msg.rules)
		}
		m.cfg.AccessToken = m.client.AccessToken()
		m.cfg.SessionCookie = m.client.SessionCookie()
		_ = m.cfg.Save(m.dataDir)
		if m.shelfCursor >= len(m.filteredBooks()) {
			m.shelfCursor = max(0, len(m.filteredBooks())-1)
		}
		m.setStatus(fmt.Sprintf("loaded %d items", len(m.books)), false)
		return m, nil

	case catalogLoadedMsg:
		if msg.bookURL != m.currentBook.BookURL {
			return m, nil
		}
		if msg.err != nil {
			if errors.Is(msg.err, api.ErrUnauthorized) {
				m.view = viewLogin
				m.loginErr = "session expired"
				return m, nil
			}
			m.chapterLoading = false
			m.setStatus("toc err: "+msg.err.Error(), true)
			return m, nil
		}
		m.chapters = msg.chapters
		if len(m.chapters) > 0 {
			if m.chapterIndex < 0 {
				m.chapterIndex = 0
			}
			if m.chapterIndex >= len(m.chapters) {
				m.chapterIndex = len(m.chapters) - 1
			}
		}
		return m, m.cmdLoadChapter(m.currentBook.BookURL, m.chapterIndex, false)

	case chapterLoadedMsg:
		if msg.bookURL != m.currentBook.BookURL || msg.index != m.chapterIndex {
			return m, nil
		}
		m.chapterLoading = false
		if msg.err != nil {
			if errors.Is(msg.err, api.ErrUnauthorized) {
				m.view = viewLogin
				m.loginErr = "session expired"
				return m, nil
			}
			m.rawChapterText = fmt.Sprintf("加载章节失败：%s\n\n按 R 重试刷新，或按 s 换源。", msg.err.Error())
			m.relayoutWithTargetRune(0)
			m.setStatus("load err", true)
			return m, nil
		}
		text := msg.text
		if m.cfg.ApplyReplaceRules && len(m.replaceRules) > 0 {
			text = reader.Purify(text, m.currentBook.Name, m.currentBook.Origin, false, m.replaceRules)
		}
		m.rawChapterText = text
		m.relayoutWithTargetRune(m.pendingCharPos)
		m.pendingCharPos = 0
		if msg.fromCache {
			m.syncState = "CACHE"
		} else {
			m.syncState = "OK"
		}
		m.recordLocalProgress(true)

		// Preload next & previous chapter silently
		var cmds []tea.Cmd
		if m.chapterIndex+1 < len(m.chapters) {
			cmds = append(cmds, m.cmdPreloadChapter(m.currentBook.BookURL, m.chapterIndex+1))
		}
		if m.chapterIndex-1 >= 0 {
			cmds = append(cmds, m.cmdPreloadChapter(m.currentBook.BookURL, m.chapterIndex-1))
		}
		if m.autoScrollOn {
			cmds = append(cmds, scheduleAutoScrollTick(m.cfg.AutoScrollSec))
		}
		return m, tea.Batch(cmds...)

	case preloadDoneMsg:
		return m, nil

	case progressSyncedMsg:
		if msg.err != nil {
			m.syncState = "LOCAL"
		} else {
			m.syncState = "OK"
		}
		return m, nil

	case bookActionMsg:
		if msg.err != nil {
			m.setStatus("err: "+msg.err.Error(), true)
			return m, nil
		}
		m.setStatus(msg.message, false)
		if msg.reload {
			return m, m.cmdLoadShelf(false)
		}
		return m, nil

	case sseSearchBatchMsg:
		if msg.sessionID != m.searchSessionID {
			return m, nil
		}
		if len(msg.books) > 0 {
			m.appendUniqueSearchResults(msg.books)
		}
		if msg.lastIndex != 0 {
			m.searchLastIdx = msg.lastIndex
		}
		if msg.err != nil {
			m.searchBusy = false
			m.setStatus("search err: "+msg.err.Error(), true)
			return m, nil
		}
		if msg.isEnd {
			m.searchBusy = false
			m.searchIsEnd = true
			m.setStatus(fmt.Sprintf("found %d", len(m.searchResults)), false)
			return m, nil
		}
		return m, waitSearchStream(m.searchStreamCh)

	case sseSourceBatchMsg:
		if msg.sessionID != m.sourceSessionID {
			return m, nil
		}
		if len(msg.books) > 0 {
			m.appendUniqueSourceResults(msg.books)
		}
		if msg.lastIndex != 0 {
			m.sourceLastIdx = msg.lastIndex
		}
		if msg.err != nil {
			m.sourceBusy = false
			m.setStatus("source err: "+msg.err.Error(), true)
			return m, nil
		}
		if msg.isEnd {
			m.sourceBusy = false
			m.sourceIsEnd = true
			m.setStatus(fmt.Sprintf("sources: %d", len(m.sourceResults)), false)
			return m, nil
		}
		return m, waitSourceStream(m.sourceStreamCh)

	case sourceSwitchedMsg:
		if msg.err != nil {
			m.setStatus("switch failed: "+msg.err.Error(), true)
			return m, nil
		}
		if msg.book != nil && msg.book.BookURL != "" {
			m.currentBook = *msg.book
		}
		m.view = viewReader
		m.chapterLoading = true
		m.pendingCharPos = 0
		m.setStatus("source switched", false)
		return m, m.cmdLoadCatalog(m.currentBook, true)

	case bookmarksLoadedMsg:
		m.bookmarksLoading = false
		if msg.err != nil {
			m.setStatus("bm err: "+msg.err.Error(), true)
			return m, nil
		}
		m.bookmarks = msg.items
		if m.bookmarkCursor >= len(m.bookmarks) {
			m.bookmarkCursor = max(0, len(m.bookmarks)-1)
		}
		return m, nil

	case contentSearchMsg:
		m.bookSearchBusy = false
		if msg.err != nil {
			m.setStatus("find err: "+msg.err.Error(), true)
			return m, nil
		}
		if msg.res != nil {
			m.bookSearchLast = int(msg.res.LastIndex)
			if msg.append {
				m.bookSearchHits = append(m.bookSearchHits, msg.res.List...)
			} else {
				m.bookSearchHits = msg.res.List
				m.bookSearchCursor = 0
			}
			m.setStatus(fmt.Sprintf("hits: %d", len(m.bookSearchHits)), false)
		}
		return m, nil
	}

	return m, nil
}

func (m *AppModel) View() string {
	if m.bossMode {
		if m.cfg.DocMode && !m.docBossShowFake {
			return m.renderPureDocBoss()
		}
		return m.boss.Render(m.width, m.height, m.cfg.LowColorMode)
	}
	if m.showHelp {
		return m.renderHelpOverlay()
	}
	switch m.view {
	case viewLogin:
		return m.viewLogin()
	case viewShelf:
		return m.viewShelf()
	case viewReader:
		return m.viewReader()
	case viewCatalog:
		return m.viewCatalog()
	case viewSearch:
		return m.viewSearch()
	case viewSources:
		return m.viewSources()
	case viewBookmarks:
		return m.viewBookmarks()
	case viewBookSearch:
		return m.viewBookSearch()
	case viewSettings:
		return m.viewSettings()
	case viewDocPicker:
		return m.viewDocPicker()
	default:
		return ""
	}
}

func (m *AppModel) isBossKey(keyStr string) bool {
	bk := m.cfg.BossKey
	if bk == "" {
		bk = "`"
	}
	return keyStr == bk || (bk == "`" && (keyStr == "~" || keyStr == "·"))
}

func (m *AppModel) isTypingInput() bool {
	if m.bossMode || m.showHelp {
		return false
	}
	switch m.view {
	case viewLogin:
		return true
	case viewShelf:
		return m.filtering
	case viewCatalog:
		return m.catalogTyping
	case viewSearch:
		return m.searchTyping
	case viewBookSearch:
		return m.bookSearchTyping
	case viewDocPicker:
		return m.docPathTyping
	default:
		return false
	}
}

// normalizeShortcutKeyMsg converts common Chinese IME full-width punctuation to ASCII shortcut keys.
func normalizeShortcutKeyMsg(msg tea.KeyMsg) tea.KeyMsg {
	if msg.Type != tea.KeyRunes || len(msg.Runes) != 1 {
		return msg
	}
	var mapped rune
	switch msg.Runes[0] {
	case '、', '／':
		mapped = '/'
	case '·':
		mapped = '`'
	case '？':
		mapped = '?'
	case '，':
		mapped = ','
	case '【':
		mapped = '['
	case '】':
		mapped = ']'
	case '「', '｛':
		mapped = '{'
	case '」', '｝':
		mapped = '}'
	default:
		return msg
	}
	msg.Runes = []rune{mapped}
	return msg
}

func isWheelUp(msg tea.MouseMsg) bool {
	return msg.Button == tea.MouseButtonWheelUp || msg.Type == tea.MouseWheelUp
}

func isWheelDown(msg tea.MouseMsg) bool {
	return msg.Button == tea.MouseButtonWheelDown || msg.Type == tea.MouseWheelDown
}

func isLeftClick(msg tea.MouseMsg) bool {
	return (msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress) || msg.Type == tea.MouseLeft
}

func (m *AppModel) handleMouseMsg(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	up := isWheelUp(msg)
	down := isWheelDown(msg)

	// Pure-MD boss mode: mouse wheel seamlessly scrolls the real Markdown document
	if m.bossMode {
		if m.cfg.DocMode && !m.docBossShowFake {
			if down {
				m.scrollDoc(3)
			} else if up {
				m.scrollDoc(-3)
			}
		}
		return m, nil
	}

	// Left-click in DocMode switches focus cleanly between MD doc and embedded novel box
	if m.view == viewReader && m.cfg.DocMode && isLeftClick(msg) {
		boxStart, boxEnd := m.docBoxYRange()
		if boxStart >= 0 && msg.Y >= boxStart && msg.Y < boxEnd {
			m.docFocusMD = false
			m.setStatus("focus:BOX", false)
		} else {
			m.docFocusMD = true
			m.setStatus("focus:MD", false)
		}
		return m, nil
	}

	if !up && !down {
		return m, nil
	}

	switch m.view {
	case viewReader:
		if m.cfg.DocMode {
			boxStart, boxEnd := m.docBoxYRange()
			inBox := boxStart >= 0 && msg.Y >= boxStart && msg.Y < boxEnd
			m.ensureFallbackDoc()
			m.doc.Render(max(m.width-2, 24), m.cfg.LowColorMode, m.docRawMode)
			docScrollable := len(m.doc.Lines) > max(m.height-4, 3)

			// If pointer is inside the embedded novel box (or doc fits on 1 screen), scroll novel box!
			if inBox || !docScrollable {
				if down {
					return m, m.scrollDown(m.cfg.ScrollStep)
				}
				return m, m.scrollUp(m.cfg.ScrollStep)
			}
			// Otherwise scroll the real Markdown document globally!
			if down {
				m.scrollDoc(3)
			} else {
				m.scrollDoc(-3)
			}
			return m, nil
		}
		if down {
			return m, m.scrollDown(m.cfg.ScrollStep)
		}
		return m, m.scrollUp(m.cfg.ScrollStep)

	case viewShelf:
		books := m.filteredBooks()
		if len(books) > 0 {
			if down && m.shelfCursor < len(books)-1 {
				m.shelfCursor++
			} else if up && m.shelfCursor > 0 {
				m.shelfCursor--
			}
		}
	case viewCatalog:
		items := m.filteredChapters()
		if len(items) > 0 {
			if down {
				m.catalogCursor = min(len(items)-1, m.catalogCursor+3)
			} else {
				m.catalogCursor = max(0, m.catalogCursor-3)
			}
		}
	case viewSearch:
		if len(m.searchResults) > 0 {
			if down && m.searchCursor < len(m.searchResults)-1 {
				m.searchCursor++
			} else if up && m.searchCursor > 0 {
				m.searchCursor--
			}
		}
	case viewSources:
		if len(m.sourceResults) > 0 {
			if down && m.sourceCursor < len(m.sourceResults)-1 {
				m.sourceCursor++
			} else if up && m.sourceCursor > 0 {
				m.sourceCursor--
			}
		}
	case viewBookmarks:
		if len(m.bookmarks) > 0 {
			if down && m.bookmarkCursor < len(m.bookmarks)-1 {
				m.bookmarkCursor++
			} else if up && m.bookmarkCursor > 0 {
				m.bookmarkCursor--
			}
		}
	case viewBookSearch:
		if len(m.bookSearchHits) > 0 {
			if down && m.bookSearchCursor < len(m.bookSearchHits)-1 {
				m.bookSearchCursor++
			} else if up && m.bookSearchCursor > 0 {
				m.bookSearchCursor--
			}
		}
	case viewSettings:
		rows := m.settingsRows()
		if down && m.settingsCursor < len(rows)-1 {
			m.settingsCursor++
		} else if up && m.settingsCursor > 0 {
			m.settingsCursor--
		}
	case viewDocPicker:
		if len(m.docFiles) > 0 {
			if down && m.docPickerCursor < len(m.docFiles)-1 {
				m.docPickerCursor++
			} else if up && m.docPickerCursor > 0 {
				m.docPickerCursor--
			}
		}
	}
	return m, nil
}

func (m *AppModel) enterBossMode() tea.Cmd {
	m.bossMode = true
	m.docBossShowFake = false
	m.showHelp = false
	m.boss.Scene = disguise.BossSceneID(m.cfg.BossScene)
	if m.progressDirty && !m.demoMode && m.currentBook.BookURL != "" {
		m.progressDirty = false
		return m.cmdSyncProgress()
	}
	return nil
}

func (m *AppModel) updateBossMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	// Restore via configured restore key (default ctrl+r) OR rapid double-press of boss key
	if k == m.cfg.RestoreKey {
		m.bossMode = false
		m.lastActivity = time.Now()
		return m, nil
	}
	if m.isBossKey(k) {
		now := time.Now()
		if now.Sub(m.lastBossPress) <= 650*time.Millisecond {
			m.bossMode = false
			m.lastBossPress = time.Time{}
			m.lastActivity = now
			return m, nil
		}
		m.lastBossPress = now
		return m, nil
	}

	// In DocMode pure-MD boss disguise, user can keep scrolling the real Markdown doc seamlessly!
	if m.cfg.DocMode && !m.docBossShowFake {
		pageStep := max(m.height-5, 5)
		switch k {
		case "j", "down":
			m.scrollDoc(3)
		case "k", "up":
			m.scrollDoc(-3)
		case "pgdown", " ", "ctrl+d":
			m.scrollDoc(pageStep)
		case "pgup", "ctrl+u":
			m.scrollDoc(-pageStep)
		case "g":
			m.docScroll = 0
		case "G":
			m.scrollDoc(100000)
		case "V":
			m.docRawMode = !m.docRawMode
			m.ensureFallbackDoc()
			m.doc.Render(max(m.width-2, 24), m.cfg.LowColorMode, m.docRawMode)
		case "}":
			m.ensureFallbackDoc()
			if line, _, ok := m.doc.NextHeadingLine(m.docScroll); ok {
				m.docScroll = line
			}
		case "{":
			m.ensureFallbackDoc()
			if line, _, ok := m.doc.PrevHeadingLine(m.docScroll); ok {
				m.docScroll = line
			}
		case "tab":
			// Switch from pure MD doc to fake Windows CLI boss screen if desired
			m.docBossShowFake = true
		}
		return m, nil
	}

	// While in CLI boss mode, Tab cycles fake work scenes (or back to pure MD); typing/Enter plays realistic CLI theater!
	switch k {
	case "tab":
		if m.cfg.DocMode && m.boss.Scene == disguise.AllBossScenes[len(disguise.AllBossScenes)-1] {
			m.docBossShowFake = false
			return m, nil
		}
		next := disguise.NextBossScene(string(m.boss.Scene))
		m.boss.Scene = next
		m.cfg.BossScene = string(next)
	case "enter":
		m.boss.SubmitFakeCommand()
	case "backspace":
		r := []rune(m.boss.ShellInput)
		if len(r) > 0 {
			m.boss.ShellInput = string(r[:len(r)-1])
		}
	default:
		if len([]rune(k)) == 1 && len(m.boss.ShellInput) < 60 {
			m.boss.ShellInput += k
		}
	}
	return m, nil
}

func (m *AppModel) setStatus(s string, isErr bool) {
	m.statusMsg = s
	m.statusIsErr = isErr
}

func (m *AppModel) currentChapterTitle() string {
	if m.chapterIndex >= 0 && m.chapterIndex < len(m.chapters) {
		t := m.chapters[m.chapterIndex].Title
		if m.cfg.ApplyReplaceRules && len(m.replaceRules) > 0 {
			t = reader.Purify(t, m.currentBook.Name, m.currentBook.Origin, true, m.replaceRules)
		}
		return t
	}
	return m.currentBook.DurChapterTitle
}

func (m *AppModel) currentCharPos() int {
	if m.lineOffset >= 0 && m.lineOffset < len(m.wrappedLines) {
		return m.wrappedLines[m.lineOffset].StartRune
	}
	return 0
}

func (m *AppModel) recordLocalProgress(markDirty bool) {
	if m.currentBook.BookURL == "" {
		return
	}
	title := m.currentChapterTitle()
	pos := m.currentCharPos()
	m.progress.UpdateLocal(m.currentBook.BookURL, m.chapterIndex, pos, title)
	// Keep in-memory shelf entry updated too
	for i := range m.books {
		if m.books[i].BookURL == m.currentBook.BookURL {
			m.books[i].DurChapterIndex = api.FlexInt64(m.chapterIndex)
			m.books[i].DurChapterPos = api.FlexInt64(pos)
			m.books[i].DurChapterTitle = title
			m.books[i].DurChapterTime = api.FlexInt64(time.Now().UnixMilli())
		}
	}
	if markDirty {
		m.progressDirty = true
		m.lastEditAt = time.Now()
	}
}

func (m *AppModel) flushProgressSyncBestEffort() {
	if m.demoMode || m.currentBook.BookURL == "" {
		return
	}
	m.recordLocalProgress(false)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = m.progress.PushCloud(ctx, m.client, m.currentBook.BookURL, m.chapterIndex, m.currentCharPos(), m.currentChapterTitle())
}

// Async command helpers

func (m *AppModel) cmdCheckServer() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		info, err := m.client.GetUserInfo(ctx)
		return userInfoMsg{info: info, err: err}
	}
}

func (m *AppModel) cmdLogin(serverURL, username, password string) tea.Cmd {
	return func() tea.Msg {
		m.client = api.NewClient(serverURL, m.cfg.APIPrefix)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := m.client.Login(ctx, username, password)
		return loginResultMsg{res: res, err: err}
	}
}

func (m *AppModel) cmdLoadShelf(refresh bool) tea.Cmd {
	if m.demoMode {
		return func() tea.Msg {
			return shelfLoadedMsg{books: demoBooks(), groups: demoGroups()}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		books, err := m.client.GetBookshelf(ctx, refresh)
		if err != nil {
			return shelfLoadedMsg{err: err}
		}
		groups, _ := m.client.GetBookGroups(ctx)
		rules, _ := m.client.GetReplaceRules(ctx)
		return shelfLoadedMsg{books: books, groups: groups, rules: rules}
	}
}

func (m *AppModel) cmdLoadCatalog(book api.Book, refresh bool) tea.Cmd {
	if m.demoMode {
		return func() tea.Msg {
			return catalogLoadedMsg{bookURL: book.BookURL, chapters: demoChapters(book.BookURL)}
		}
	}
	return func() tea.Msg {
		if !refresh {
			if cached, ok := m.cache.GetCatalog(book.BookURL); ok && len(cached) > 0 {
				// Use cache immediately if network fails or when quick opening; try fresh first with short timeout
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				fresh, err := m.client.GetChapterList(ctx, book.BookURL, book.Origin, false)
				if err == nil && len(fresh) > 0 {
					m.cache.PutCatalog(book.BookURL, fresh)
					return catalogLoadedMsg{bookURL: book.BookURL, chapters: fresh}
				}
				return catalogLoadedMsg{bookURL: book.BookURL, chapters: cached, fromCache: true}
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		chapters, err := m.client.GetChapterList(ctx, book.BookURL, book.Origin, refresh)
		if err != nil {
			if cached, ok := m.cache.GetCatalog(book.BookURL); ok && len(cached) > 0 {
				return catalogLoadedMsg{bookURL: book.BookURL, chapters: cached, fromCache: true}
			}
			return catalogLoadedMsg{bookURL: book.BookURL, err: err}
		}
		m.cache.PutCatalog(book.BookURL, chapters)
		return catalogLoadedMsg{bookURL: book.BookURL, chapters: chapters}
	}
}

func (m *AppModel) cmdLoadChapter(bookURL string, index int, refresh bool) tea.Cmd {
	if m.demoMode {
		return func() tea.Msg {
			return chapterLoadedMsg{
				bookURL: bookURL,
				index:   index,
				text:    demoChapterContent(bookURL, index),
			}
		}
	}
	return func() tea.Msg {
		if !refresh {
			if cached, ok := m.cache.GetChapter(bookURL, index); ok && strings.TrimSpace(cached) != "" {
				return chapterLoadedMsg{bookURL: bookURL, index: index, text: cached, fromCache: true}
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		text, err := m.client.GetBookContent(ctx, bookURL, index, refresh, true)
		if err != nil {
			return chapterLoadedMsg{bookURL: bookURL, index: index, err: err}
		}
		m.cache.PutChapter(bookURL, index, text)
		return chapterLoadedMsg{bookURL: bookURL, index: index, text: text}
	}
}

func (m *AppModel) cmdPreloadChapter(bookURL string, index int) tea.Cmd {
	if m.demoMode {
		return nil
	}
	return func() tea.Msg {
		if _, ok := m.cache.GetChapter(bookURL, index); ok {
			return preloadDoneMsg{bookURL: bookURL, index: index}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if text, err := m.client.GetBookContent(ctx, bookURL, index, false, true); err == nil && text != "" {
			m.cache.PutChapter(bookURL, index, text)
		}
		return preloadDoneMsg{bookURL: bookURL, index: index}
	}
}

func (m *AppModel) cmdSyncProgress() tea.Cmd {
	if m.demoMode || m.currentBook.BookURL == "" {
		return nil
	}
	bookURL := m.currentBook.BookURL
	idx := m.chapterIndex
	pos := m.currentCharPos()
	title := m.currentChapterTitle()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := m.progress.PushCloud(ctx, m.client, bookURL, idx, pos, title)
		return progressSyncedMsg{bookURL: bookURL, index: idx, err: err}
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
