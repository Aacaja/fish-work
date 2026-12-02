package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// SSEBatch represents a single streamed batch of books/sources from Reader3 SSE endpoints.
type SSEBatch struct {
	Books     []Book
	LastIndex int
	IsEnd     bool
}

type sseEnvelope struct {
	Data      []Book    `json:"data"`
	LastIndex FlexInt64 `json:"lastIndex"`
	IsEnd     bool      `json:"isEnd"`
	ErrorMsg  string    `json:"errorMsg"`
}

// SearchBookMultiSSE streams multi-source search results from /reader3/searchBookMultiSSE.
func (c *Client) SearchBookMultiSSE(
	ctx context.Context,
	keyword string,
	lastIndex int,
	page int,
	concurrent int,
	onBatch func(SSEBatch),
) (int, bool, error) {
	if page <= 0 {
		page = 1
	}
	if concurrent <= 0 {
		concurrent = 4
	}
	q := url.Values{}
	q.Set("key", keyword)
	q.Set("concurrentCount", strconv.Itoa(concurrent))
	q.Set("lastIndex", strconv.Itoa(lastIndex))
	q.Set("page", strconv.Itoa(page))

	nextIdx, isEnd, err := c.streamBookSSE(ctx, "/searchBookMultiSSE", q, onBatch)
	if err != nil && ctx.Err() == nil {
		// Graceful fallback to non-SSE search if SSE is blocked by a proxy.
		if books, ferr := c.SearchBookMultiFallback(ctx, keyword, page); ferr == nil {
			if onBatch != nil && len(books) > 0 {
				onBatch(SSEBatch{Books: books, IsEnd: true})
			}
			return lastIndex, true, nil
		}
	}
	return nextIdx, isEnd, err
}

// SearchBookSourceSSE streams alternative sources for a book from /reader3/searchBookSourceSSE.
func (c *Client) SearchBookSourceSSE(
	ctx context.Context,
	bookURL string,
	lastIndex int,
	concurrent int,
	onBatch func(SSEBatch),
) (int, bool, error) {
	if concurrent <= 0 {
		concurrent = 4
	}
	q := url.Values{}
	q.Set("url", bookURL)
	q.Set("concurrentCount", strconv.Itoa(concurrent))
	q.Set("lastIndex", strconv.Itoa(lastIndex))

	return c.streamBookSSE(ctx, "/searchBookSourceSSE", q, onBatch)
}

func (c *Client) streamBookSSE(
	ctx context.Context,
	path string,
	query url.Values,
	onBatch func(SSEBatch),
) (int, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Endpoint(path, query), nil)
	if err != nil {
		return -1, false, err
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Referer", c.baseURL+"/")

	resp, err := c.sseClient.Do(req)
	if err != nil {
		return -1, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return -1, false, fmt.Errorf("%w (HTTP %d)", ErrUnauthorized, resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return -1, false, fmt.Errorf("SSE HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	return parseSSEStream(resp.Body, onBatch)
}

func parseSSEStream(r io.Reader, onBatch func(SSEBatch)) (int, bool, error) {
	scanner := bufio.NewScanner(r)
	// Allow large SSE frames up to 2MB
	scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)

	var eventName string
	var dataLines []string
	lastIdx := -1
	isEnd := false

	dispatch := func() error {
		if len(dataLines) == 0 && eventName == "" {
			return nil
		}
		payload := strings.TrimSpace(strings.Join(dataLines, "\n"))
		ev := strings.TrimSpace(eventName)
		if ev == "" {
			ev = "message"
		}
		eventName = ""
		dataLines = nil

		if payload == "" {
			if ev == "end" {
				isEnd = true
			}
			return nil
		}

		switch ev {
		case "error":
			var env sseEnvelope
			if json.Unmarshal([]byte(payload), &env) == nil && env.ErrorMsg != "" {
				if isAuthErrorMsg(env.ErrorMsg) {
					return fmt.Errorf("%w: %s", ErrUnauthorized, env.ErrorMsg)
				}
				return errors.New(env.ErrorMsg)
			}
			return errors.New(truncate(payload, 140))

		case "end":
			isEnd = true
			var env sseEnvelope
			if json.Unmarshal([]byte(payload), &env) == nil {
				if env.LastIndex != 0 {
					lastIdx = int(env.LastIndex)
				}
				if env.IsEnd {
					isEnd = true
				}
			}
			if onBatch != nil {
				onBatch(SSEBatch{LastIndex: lastIdx, IsEnd: isEnd})
			}

		default: // "message"
			var books []Book
			var env sseEnvelope
			if err := json.Unmarshal([]byte(payload), &env); err == nil && (len(env.Data) > 0 || env.LastIndex != 0 || env.IsEnd) {
				books = env.Data
				if env.LastIndex != 0 {
					lastIdx = int(env.LastIndex)
				}
				if env.IsEnd {
					isEnd = true
				}
			} else if err := json.Unmarshal([]byte(payload), &books); err != nil {
				// Single book object fallback
				var single Book
				if err2 := json.Unmarshal([]byte(payload), &single); err2 == nil && single.BookURL != "" {
					books = []Book{single}
				}
			}
			if len(books) > 0 && onBatch != nil {
				onBatch(SSEBatch{Books: books, LastIndex: lastIdx, IsEnd: isEnd})
			}
		}
		return nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if err := dispatch(); err != nil {
				return lastIdx, isEnd, err
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if err := dispatch(); err != nil {
		return lastIdx, isEnd, err
	}
	if err := scanner.Err(); err != nil {
		return lastIdx, isEnd, err
	}
	return lastIdx, isEnd, nil
}
