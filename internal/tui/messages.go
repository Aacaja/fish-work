package tui

import (
	"github.com/Aacaja/fish-work/internal/api"
)

type viewMode int

const (
	viewLogin viewMode = iota
	viewShelf
	viewReader
	viewCatalog
	viewSearch
	viewSources
	viewBookmarks
	viewBookSearch
	viewSettings
	viewDocPicker
)

type tickBossMsg struct{}
type tickIdleMsg struct{}
type tickAutoScrollMsg struct{}
type tickSyncCheckMsg struct{}

type userInfoMsg struct {
	info *api.UserInfo
	err  error
}

type loginResultMsg struct {
	res *api.LoginResult
	err error
}

type shelfLoadedMsg struct {
	books  []api.Book
	groups []api.BookGroup
	rules  []api.ReplaceRule
	err    error
}

type catalogLoadedMsg struct {
	bookURL  string
	chapters []api.Chapter
	fromCache bool
	err      error
}

type chapterLoadedMsg struct {
	bookURL   string
	index     int
	text      string
	fromCache bool
	err       error
}

type preloadDoneMsg struct {
	bookURL string
	index   int
}

type progressSyncedMsg struct {
	bookURL string
	index   int
	err     error
}

type bookActionMsg struct {
	message string
	reload  bool
	err     error
}

type sseSearchBatchMsg struct {
	sessionID int
	books     []api.Book
	lastIndex int
	isEnd     bool
	err       error
}

type sseSourceBatchMsg struct {
	sessionID int
	books     []api.Book
	lastIndex int
	isEnd     bool
	err       error
}

type sourceSwitchedMsg struct {
	book *api.Book
	err  error
}

type bookmarksLoadedMsg struct {
	items []api.Bookmark
	err   error
}

type contentSearchMsg struct {
	res    *api.ContentSearchResult
	append bool
	err    error
}
