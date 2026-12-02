package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestClientFullFlowAndSSE(t *testing.T) {
	var seenUA string
	var savedProgress map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")

		switch r.URL.Path {
		case "/reader3/getUserInfo":
			_, _ = w.Write([]byte(`{"isSuccess":true,"errorMsg":"","data":{"secure":true,"secureKey":true}}`))

		case "/reader3/login":
			http.SetCookie(w, &http.Cookie{Name: "reader.session", Value: "sess-123", Path: "/"})
			_, _ = w.Write([]byte(`{"isSuccess":true,"errorMsg":"","data":{"accessToken":"tok-abc"}}`))

		case "/reader3/getBookshelf":
			if r.URL.Query().Get("accessToken") != "tok-abc" {
				_, _ = w.Write([]byte(`{"isSuccess":false,"errorMsg":"请先登录"}`))
				return
			}
			_, _ = w.Write([]byte(`{"isSuccess":true,"data":[{"bookUrl":"https://src/b1","name":"测试书","author":"作者A","totalChapterNum":"120","durChapterIndex":5,"durChapterPos":42}]}`))

		case "/reader3/getChapterList":
			_, _ = w.Write([]byte(`{"isSuccess":true,"data":[{"url":"c0","title":"第一章","index":0},{"url":"c1","title":"第二章","index":1}]}`))

		case "/reader3/getBookContent":
			_, _ = w.Write([]byte(`{"isSuccess":true,"data":"第一段正文内容。\n第二段正文内容。"}`))

		case "/reader3/saveBookProgress":
			_ = json.NewDecoder(r.Body).Decode(&savedProgress)
			_, _ = w.Write([]byte(`{"isSuccess":true,"data":null}`))

		case "/reader3/searchBookMultiSSE":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: message\ndata: {\"data\":[{\"bookUrl\":\"https://src/s1\",\"name\":\"凡人\",\"origin\":\"srcA\"}],\"lastIndex\":3}\n\n")
			fmt.Fprint(w, "event: end\ndata: {\"lastIndex\":5,\"isEnd\":true}\n\n")

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "/reader3")
	ctx := context.Background()

	info, err := c.GetUserInfo(ctx)
	if err != nil || !info.Secure {
		t.Fatalf("GetUserInfo failed: info=%+v err=%v", info, err)
	}
	if !strings.Contains(seenUA, "Mozilla/5.0") {
		t.Fatalf("expected browser-like User-Agent, got %q", seenUA)
	}

	res, err := c.Login(ctx, "alice", "secret")
	if err != nil || res.AccessToken != "tok-abc" {
		t.Fatalf("Login failed: res=%+v err=%v", res, err)
	}
	if c.SessionCookie() != "sess-123" {
		t.Fatalf("expected reader.session cookie, got %q", c.SessionCookie())
	}

	books, err := c.GetBookshelf(ctx, false)
	if err != nil || len(books) != 1 || books[0].TotalChapterNum != 120 {
		t.Fatalf("GetBookshelf unexpected: books=%+v err=%v", books, err)
	}

	chaps, err := c.GetChapterList(ctx, books[0].BookURL, "", false)
	if err != nil || len(chaps) != 2 {
		t.Fatalf("GetChapterList unexpected: chaps=%+v err=%v", chaps, err)
	}

	text, err := c.GetBookContent(ctx, books[0].BookURL, 0, false, true)
	if err != nil || !strings.Contains(text, "第一段") {
		t.Fatalf("GetBookContent unexpected: text=%q err=%v", text, err)
	}

	if err := c.SaveBookProgress(ctx, books[0].BookURL, 1, 88, "第二章"); err != nil {
		t.Fatalf("SaveBookProgress failed: %v", err)
	}
	if savedProgress["url"] != books[0].BookURL {
		t.Fatalf("unexpected progress payload: %+v", savedProgress)
	}

	var streamed []Book
	lastIdx, isEnd, err := c.SearchBookMultiSSE(ctx, "凡人", -1, 1, 4, func(b SSEBatch) {
		streamed = append(streamed, b.Books...)
	})
	if err != nil || !isEnd || lastIdx != 5 || len(streamed) != 1 || streamed[0].Name != "凡人" {
		t.Fatalf("SSE search unexpected: streamed=%+v lastIdx=%d isEnd=%v err=%v", streamed, lastIdx, isEnd, err)
	}
}

func TestLiveAcajaHandshake(t *testing.T) {
	if os.Getenv("LIVE_READER_TEST") != "1" {
		t.Skip("set LIVE_READER_TEST=1 to run live handshake against reader.acaja.vip")
	}
	c := NewClient("https://reader.acaja.vip", "/reader3")
	info, err := c.GetUserInfo(context.Background())
	if err != nil {
		t.Fatalf("live GetUserInfo failed: %v", err)
	}
	if !info.Secure {
		t.Fatalf("expected reader.acaja.vip secure=true, got %+v", info)
	}
	if c.SessionCookie() == "" {
		t.Fatalf("expected reader.session cookie from live server")
	}
}

