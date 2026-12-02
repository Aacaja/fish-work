package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"
)

const defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// ErrUnauthorized indicates the Reader3 session/token has expired or requires login.
var ErrUnauthorized = errors.New("authentication required")

// Client communicates with a hectorqin/reader (Reader3) server.
type Client struct {
	baseURL    string
	apiPrefix  string
	httpClient *http.Client
	sseClient  *http.Client

	mu          sync.RWMutex
	accessToken string
	sessionVal  string
	username    string
	password    string
}

// NewClient creates a new Reader3 API client.
func NewClient(serverURL, apiPrefix string) *Client {
	jar, _ := cookiejar.New(nil)
	serverURL = strings.TrimRight(strings.TrimSpace(serverURL), "/")
	if serverURL == "" {
		serverURL = "https://reader.acaja.vip"
	}
	apiPrefix = strings.TrimRight(strings.TrimSpace(apiPrefix), "/")
	if apiPrefix == "" {
		apiPrefix = "/reader3"
	}
	if !strings.HasPrefix(apiPrefix, "/") {
		apiPrefix = "/" + apiPrefix
	}

	transport := &http.Transport{
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     60 * time.Second,
	}

	return &Client{
		baseURL:   serverURL,
		apiPrefix: apiPrefix,
		httpClient: &http.Client{
			Jar:       jar,
			Transport: transport,
			Timeout:   45 * time.Second,
		},
		sseClient: &http.Client{
			Jar:       jar,
			Transport: transport,
			Timeout:   0, // controlled by context
		},
	}
}

// SetCredentials configures saved credentials/tokens on the client.
func (c *Client) SetCredentials(username, password, accessToken, sessionCookie string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.username = username
	c.password = password
	c.accessToken = accessToken
	c.sessionVal = sessionCookie
	if sessionCookie != "" {
		if u, err := url.Parse(c.baseURL); err == nil {
			c.httpClient.Jar.SetCookies(u, []*http.Cookie{
				{Name: "reader.session", Value: sessionCookie, Path: "/"},
			})
		}
	}
}

// AccessToken returns the current access token.
func (c *Client) AccessToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.accessToken
}

// SessionCookie returns the current reader.session cookie value if present.
func (c *Client) SessionCookie() string {
	c.mu.RLock()
	val := c.sessionVal
	c.mu.RUnlock()
	if u, err := url.Parse(c.baseURL); err == nil {
		for _, ck := range c.httpClient.Jar.Cookies(u) {
			if ck.Name == "reader.session" && ck.Value != "" {
				return ck.Value
			}
		}
	}
	return val
}

// Endpoint builds a full Reader3 API URL with optional query params and accessToken.
func (c *Client) Endpoint(path string, query url.Values) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	q := url.Values{}
	for k, vals := range query {
		for _, v := range vals {
			q.Add(k, v)
		}
	}
	if tok := c.AccessToken(); tok != "" && q.Get("accessToken") == "" {
		q.Set("accessToken", tok)
	}
	full := c.baseURL + c.apiPrefix + path
	if encoded := q.Encode(); encoded != "" {
		full += "?" + encoded
	}
	return full
}

func (c *Client) doJSON(ctx context.Context, method, path string, query url.Values, body any, out any) error {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.Endpoint(path, query), bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", c.baseURL+"/")
	req.Header.Set("Origin", c.baseURL)
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	for _, ck := range resp.Cookies() {
		if ck.Name == "reader.session" && ck.Value != "" {
			c.mu.Lock()
			c.sessionVal = ck.Value
			c.mu.Unlock()
		}
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%w (HTTP %d)", ErrUnauthorized, resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(raw), 180))
	}

	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode %s: %w (body: %s)", path, err, truncate(string(raw), 160))
	}
	return nil
}

func isAuthErrorMsg(msg string) bool {
	low := strings.ToLower(msg)
	return strings.Contains(low, "登录") ||
		strings.Contains(low, "login") ||
		strings.Contains(low, "token") ||
		strings.Contains(low, "权限") ||
		strings.Contains(low, "unauthorized")
}

// GetUserInfo checks server status and authentication mode.
func (c *Client) GetUserInfo(ctx context.Context) (*UserInfo, error) {
	var resp APIResponse[UserInfo]
	if err := c.doJSON(ctx, http.MethodGet, "/getUserInfo", nil, nil, &resp); err != nil {
		return nil, err
	}
	if !resp.IsSuccess {
		if isAuthErrorMsg(resp.ErrorMsg) {
			return nil, fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
		}
		return nil, errors.New(resp.ErrorMsg)
	}
	return &resp.Data, nil
}

// Login authenticates with Reader3 and persists accessToken + reader.session cookie.
func (c *Client) Login(ctx context.Context, username, password string) (*LoginResult, error) {
	payload := map[string]any{
		"username": username,
		"password": password,
		"isLogin":  true,
	}
	var resp APIResponse[LoginResult]
	if err := c.doJSON(ctx, http.MethodPost, "/login", nil, payload, &resp); err != nil {
		return nil, err
	}
	if !resp.IsSuccess {
		return nil, errors.New(nonEmpty(resp.ErrorMsg, "login failed"))
	}
	c.mu.Lock()
	c.username = username
	c.password = password
	if resp.Data.AccessToken != "" {
		c.accessToken = resp.Data.AccessToken
	}
	c.mu.Unlock()
	return &resp.Data, nil
}

// TryRelogin re-authenticates using stored username/password when a session expires.
func (c *Client) TryRelogin(ctx context.Context) error {
	c.mu.RLock()
	u, p := c.username, c.password
	c.mu.RUnlock()
	if u == "" || p == "" {
		return ErrUnauthorized
	}
	_, err := c.Login(ctx, u, p)
	return err
}

func (c *Client) withRelogin(ctx context.Context, fn func() error) error {
	err := fn()
	if err != nil && errors.Is(err, ErrUnauthorized) {
		if rerr := c.TryRelogin(ctx); rerr == nil {
			return fn()
		}
	}
	return err
}

// GetBookshelf fetches all books on the user's shelf.
func (c *Client) GetBookshelf(ctx context.Context, refresh bool) ([]Book, error) {
	var books []Book
	err := c.withRelogin(ctx, func() error {
		q := url.Values{}
		if refresh {
			q.Set("refresh", "1")
		} else {
			q.Set("refresh", "0")
		}
		var resp APIResponse[[]Book]
		if err := c.doJSON(ctx, http.MethodGet, "/getBookshelf", q, nil, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "getBookshelf failed"))
		}
		books = resp.Data
		return nil
	})
	return books, err
}

// GetBookGroups fetches user-defined shelf groups.
func (c *Client) GetBookGroups(ctx context.Context) ([]BookGroup, error) {
	var groups []BookGroup
	err := c.withRelogin(ctx, func() error {
		var resp APIResponse[[]BookGroup]
		if err := c.doJSON(ctx, http.MethodGet, "/getBookGroups", nil, nil, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "getBookGroups failed"))
		}
		groups = resp.Data
		return nil
	})
	return groups, err
}

// GetChapterList retrieves the chapter catalog for a book.
func (c *Client) GetChapterList(ctx context.Context, bookURL, bookSourceURL string, refresh bool) ([]Chapter, error) {
	var chapters []Chapter
	err := c.withRelogin(ctx, func() error {
		payload := map[string]any{
			"url":     bookURL,
			"refresh": boolToInt(refresh),
		}
		if bookSourceURL != "" {
			payload["bookSourceUrl"] = bookSourceURL
		}
		var resp APIResponse[[]Chapter]
		if err := c.doJSON(ctx, http.MethodPost, "/getChapterList", nil, payload, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "getChapterList failed"))
		}
		chapters = resp.Data
		return nil
	})
	return chapters, err
}

// GetBookContent retrieves the text body for a specific chapter index.
func (c *Client) GetBookContent(ctx context.Context, bookURL string, index int, refresh, cache bool) (string, error) {
	var content string
	err := c.withRelogin(ctx, func() error {
		payload := map[string]any{
			"url":   bookURL,
			"index": index,
		}
		if refresh {
			payload["refresh"] = 1
		}
		if cache {
			payload["cache"] = 1
		}
		var resp APIResponse[string]
		if err := c.doJSON(ctx, http.MethodPost, "/getBookContent", nil, payload, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "getBookContent failed"))
		}
		content = resp.Data
		return nil
	})
	return content, err
}

// SaveBookProgress pushes the user's reading progress to Reader3.
func (c *Client) SaveBookProgress(ctx context.Context, bookURL string, index, pos int, title string) error {
	return c.withRelogin(ctx, func() error {
		payload := map[string]any{
			"url":   bookURL,
			"index": index,
		}
		if pos >= 0 {
			payload["pos"] = pos
			payload["durChapterPos"] = pos
		}
		if title != "" {
			payload["title"] = title
			payload["durChapterTitle"] = title
		}
		var resp APIResponse[any]
		if err := c.doJSON(ctx, http.MethodPost, "/saveBookProgress", nil, payload, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "saveBookProgress failed"))
		}
		return nil
	})
}

// SaveBook adds or updates a book on the bookshelf.
func (c *Client) SaveBook(ctx context.Context, book Book) (*Book, error) {
	var saved Book
	err := c.withRelogin(ctx, func() error {
		var resp APIResponse[Book]
		if err := c.doJSON(ctx, http.MethodPost, "/saveBook", nil, book.ToPayload(), &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "saveBook failed"))
		}
		saved = resp.Data
		return nil
	})
	return &saved, err
}

// DeleteBook removes a book from the bookshelf.
func (c *Client) DeleteBook(ctx context.Context, book Book) error {
	return c.withRelogin(ctx, func() error {
		var resp APIResponse[any]
		err := c.doJSON(ctx, http.MethodPost, "/deleteBook", nil, book.ToPayload(), &resp)
		if err != nil {
			// Fallback to /deleteBooks batch endpoint
			var resp2 APIResponse[any]
			if err2 := c.doJSON(ctx, http.MethodPost, "/deleteBooks", nil, []map[string]any{book.ToPayload()}, &resp2); err2 != nil {
				return err
			}
			if !resp2.IsSuccess {
				return errors.New(nonEmpty(resp2.ErrorMsg, "deleteBooks failed"))
			}
			return nil
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "deleteBook failed"))
		}
		return nil
	})
}

// SetBookSource switches a book to a new book source.
func (c *Client) SetBookSource(ctx context.Context, oldBookURL, newBookURL, bookSourceURL string) (*Book, error) {
	var updated Book
	err := c.withRelogin(ctx, func() error {
		payload := map[string]any{
			"bookUrl":       oldBookURL,
			"newUrl":        newBookURL,
			"bookSourceUrl": bookSourceURL,
		}
		var resp APIResponse[Book]
		if err := c.doJSON(ctx, http.MethodPost, "/setBookSource", nil, payload, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "setBookSource failed"))
		}
		updated = resp.Data
		return nil
	})
	return &updated, err
}

// GetReplaceRules fetches the user's text purification rules.
func (c *Client) GetReplaceRules(ctx context.Context) ([]ReplaceRule, error) {
	var rules []ReplaceRule
	err := c.withRelogin(ctx, func() error {
		var resp APIResponse[[]ReplaceRule]
		if err := c.doJSON(ctx, http.MethodGet, "/getReplaceRules", nil, nil, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "getReplaceRules failed"))
		}
		rules = resp.Data
		return nil
	})
	return rules, err
}

// GetBookmarks fetches all user bookmarks.
func (c *Client) GetBookmarks(ctx context.Context) ([]Bookmark, error) {
	var list []Bookmark
	err := c.withRelogin(ctx, func() error {
		var resp APIResponse[[]Bookmark]
		if err := c.doJSON(ctx, http.MethodGet, "/getBookmarks", nil, nil, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "getBookmarks failed"))
		}
		list = resp.Data
		return nil
	})
	return list, err
}

// SaveBookmark creates or updates a cloud bookmark.
func (c *Client) SaveBookmark(ctx context.Context, bm Bookmark) error {
	return c.withRelogin(ctx, func() error {
		var resp APIResponse[any]
		if err := c.doJSON(ctx, http.MethodPost, "/saveBookmark", nil, bm, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "saveBookmark failed"))
		}
		return nil
	})
}

// DeleteBookmarks deletes one or more cloud bookmarks.
func (c *Client) DeleteBookmarks(ctx context.Context, bms []Bookmark) error {
	return c.withRelogin(ctx, func() error {
		var resp APIResponse[any]
		if err := c.doJSON(ctx, http.MethodPost, "/deleteBookmarks", nil, bms, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "deleteBookmarks failed"))
		}
		return nil
	})
}

// SearchBookContent searches inside a book's chapters for a keyword.
func (c *Client) SearchBookContent(ctx context.Context, bookURL, keyword string, lastIndex int) (*ContentSearchResult, error) {
	var res ContentSearchResult
	err := c.withRelogin(ctx, func() error {
		payload := map[string]any{
			"url":       bookURL,
			"keyword":   keyword,
			"lastIndex": lastIndex,
		}
		var resp APIResponse[ContentSearchResult]
		if err := c.doJSON(ctx, http.MethodPost, "/searchBookContent", nil, payload, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "searchBookContent failed"))
		}
		res = resp.Data
		return nil
	})
	return &res, err
}

// CacheBookOnServer asks the Reader3 server to pre-cache the given books.
func (c *Client) CacheBookOnServer(ctx context.Context, bookURLs []string) error {
	return c.withRelogin(ctx, func() error {
		payload := map[string]any{
			"bookUrlList": bookURLs,
		}
		var resp APIResponse[any]
		if err := c.doJSON(ctx, http.MethodPost, "/cacheBookOnServer", nil, payload, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "cacheBookOnServer failed"))
		}
		return nil
	})
}

// SearchBookMultiFallback performs a non-SSE book search if SSE fails.
func (c *Client) SearchBookMultiFallback(ctx context.Context, keyword string, page int) ([]Book, error) {
	var books []Book
	err := c.withRelogin(ctx, func() error {
		payload := map[string]any{
			"key":  keyword,
			"page": page,
		}
		var resp APIResponse[[]Book]
		if err := c.doJSON(ctx, http.MethodPost, "/searchBookMulti", nil, payload, &resp); err != nil {
			return err
		}
		if !resp.IsSuccess {
			if isAuthErrorMsg(resp.ErrorMsg) {
				return fmt.Errorf("%w: %s", ErrUnauthorized, resp.ErrorMsg)
			}
			return errors.New(nonEmpty(resp.ErrorMsg, "searchBookMulti failed"))
		}
		books = resp.Data
		return nil
	})
	return books, err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func truncate(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen]) + "..."
}
