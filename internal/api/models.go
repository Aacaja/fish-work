package api

import (
	"encoding/json"
	"strconv"
	"strings"
)

// APIResponse is the standard Reader3 JSON response envelope.
type APIResponse[T any] struct {
	IsSuccess bool   `json:"isSuccess"`
	ErrorMsg  string `json:"errorMsg"`
	Data      T      `json:"data"`
}

// FlexInt64 gracefully unmarshals JSON numbers or numeric strings.
type FlexInt64 int64

func (f *FlexInt64) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	if strings.HasPrefix(s, "\"") && strings.HasSuffix(s, "\"") {
		unq, err := strconv.Unquote(s)
		if err != nil {
			*f = 0
			return nil
		}
		if unq == "" {
			*f = 0
			return nil
		}
		if v, err := strconv.ParseInt(unq, 10, 64); err == nil {
			*f = FlexInt64(v)
			return nil
		}
		if fv, err := strconv.ParseFloat(unq, 64); err == nil {
			*f = FlexInt64(int64(fv))
			return nil
		}
		*f = 0
		return nil
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		*f = FlexInt64(v)
		return nil
	}
	if fv, err := strconv.ParseFloat(s, 64); err == nil {
		*f = FlexInt64(int64(fv))
		return nil
	}
	*f = 0
	return nil
}

// UserInfo represents /reader3/getUserInfo response data.
type UserInfo struct {
	Secure    bool            `json:"secure"`
	SecureKey bool            `json:"secureKey"`
	Username  string          `json:"username"`
	UserInfo  json.RawMessage `json:"userInfo,omitempty"`
}

// LoginResult represents /reader3/login response data.
type LoginResult struct {
	AccessToken string `json:"accessToken"`
	Username    string `json:"username,omitempty"`
}

// Book represents a book item on the Reader3 bookshelf or in search results.
type Book struct {
	BookURL            string    `json:"bookUrl"`
	TocURL             string    `json:"tocUrl,omitempty"`
	Origin             string    `json:"origin,omitempty"`
	OriginName         string    `json:"originName,omitempty"`
	Name               string    `json:"name"`
	Author             string    `json:"author,omitempty"`
	Kind               string    `json:"kind,omitempty"`
	CustomTag          string    `json:"customTag,omitempty"`
	CoverURL           string    `json:"coverUrl,omitempty"`
	CustomCoverURL     string    `json:"customCoverUrl,omitempty"`
	Intro              string    `json:"intro,omitempty"`
	CustomIntro        string    `json:"customIntro,omitempty"`
	WordCount          string    `json:"wordCount,omitempty"`
	LatestChapterTitle string    `json:"latestChapterTitle,omitempty"`
	LatestChapterTime  FlexInt64 `json:"latestChapterTime,omitempty"`
	LastCheckTime      FlexInt64 `json:"lastCheckTime,omitempty"`
	LastCheckCount     FlexInt64 `json:"lastCheckCount,omitempty"`
	TotalChapterNum    FlexInt64 `json:"totalChapterNum,omitempty"`
	DurChapterTitle    string    `json:"durChapterTitle,omitempty"`
	DurChapterIndex    FlexInt64 `json:"durChapterIndex,omitempty"`
	DurChapterPos      FlexInt64 `json:"durChapterPos,omitempty"`
	DurChapterTime     FlexInt64 `json:"durChapterTime,omitempty"`
	CanUpdate          bool      `json:"canUpdate,omitempty"`
	Order              FlexInt64 `json:"order,omitempty"`
	OriginOrder        FlexInt64 `json:"originOrder,omitempty"`
	Group              FlexInt64 `json:"group,omitempty"`
	Type               FlexInt64 `json:"type,omitempty"`
	Variable           string    `json:"variable,omitempty"`
	ReadConfig         any       `json:"readConfig,omitempty"`
	// Raw preserves unknown fields when saving/deleting books back to Reader3.
	Raw map[string]any `json:"-"`
}

// UnmarshalJSON parses known Book fields while also retaining the full raw map for lossless round-trip saves.
func (b *Book) UnmarshalJSON(data []byte) error {
	type Alias Book
	var aux Alias
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*b = Book(aux)
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err == nil {
		b.Raw = raw
	}
	return nil
}

// ToPayload returns a map suitable for /saveBook or /deleteBook preserving unknown fields.
func (b Book) ToPayload() map[string]any {
	out := make(map[string]any, len(b.Raw)+8)
	for k, v := range b.Raw {
		out[k] = v
	}
	if b.BookURL != "" {
		out["bookUrl"] = b.BookURL
	}
	if b.Name != "" {
		out["name"] = b.Name
	}
	if b.Author != "" {
		out["author"] = b.Author
	}
	if b.Origin != "" {
		out["origin"] = b.Origin
	}
	if b.OriginName != "" {
		out["originName"] = b.OriginName
	}
	if b.TocURL != "" {
		out["tocUrl"] = b.TocURL
	}
	return out
}

// Chapter represents a single entry from /reader3/getChapterList.
type Chapter struct {
	URL     string    `json:"url"`
	Title   string    `json:"title"`
	BookURL string    `json:"bookUrl,omitempty"`
	Index   FlexInt64 `json:"index"`
	IsVIP   bool      `json:"isVip,omitempty"`
	IsPay   bool      `json:"isPay,omitempty"`
	WordCnt string    `json:"wordCount,omitempty"`
}

// BookGroup represents a shelf group from /reader3/getBookGroups.
type BookGroup struct {
	GroupID   FlexInt64 `json:"groupId"`
	GroupName string    `json:"groupName"`
	Order     FlexInt64 `json:"order,omitempty"`
	Show      bool      `json:"show,omitempty"`
}

// ReplaceRule represents a text purification rule from /reader3/getReplaceRules.
type ReplaceRule struct {
	ID           FlexInt64 `json:"id"`
	Name         string    `json:"name"`
	Group        string    `json:"group,omitempty"`
	Pattern      string    `json:"pattern"`
	Replacement  string    `json:"replacement"`
	Scope        string    `json:"scope,omitempty"`
	ScopeTitle   bool      `json:"scopeTitle,omitempty"`
	ScopeContent bool      `json:"scopeContent,omitempty"`
	ExcludeScope string    `json:"excludeScope,omitempty"`
	IsEnabled    bool      `json:"isEnabled"`
	IsRegex      bool      `json:"isRegex"`
	Order        FlexInt64 `json:"order,omitempty"`
}

// Bookmark represents a Reader3 cloud bookmark.
type Bookmark struct {
	Time         FlexInt64 `json:"time"`
	BookName     string    `json:"bookName"`
	BookAuthor   string    `json:"bookAuthor"`
	ChapterIndex FlexInt64 `json:"chapterIndex"`
	ChapterPos   FlexInt64 `json:"chapterPos"`
	ChapterName  string    `json:"chapterName"`
	BookText     string    `json:"bookText"`
	Content      string    `json:"content"`
}

// ContentSearchHit represents a match from /reader3/searchBookContent.
type ContentSearchHit struct {
	ChapterIndex FlexInt64 `json:"chapterIndex"`
	ChapterTitle string    `json:"chapterTitle"`
	Text         string    `json:"text"`
	Pos          FlexInt64 `json:"pos"`
	Query        string    `json:"query,omitempty"`
}

// ContentSearchResult represents /reader3/searchBookContent response data.
type ContentSearchResult struct {
	LastIndex FlexInt64          `json:"lastIndex"`
	List      []ContentSearchHit `json:"list"`
}

// BookSource represents an available book source from /reader3/getBookSources.
type BookSource struct {
	BookSourceURL   string `json:"bookSourceUrl"`
	BookSourceName  string `json:"bookSourceName"`
	BookSourceGroup string `json:"bookSourceGroup,omitempty"`
	Enabled         bool   `json:"enabled"`
}
