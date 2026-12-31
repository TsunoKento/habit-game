package handler_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"habit-game/internal/handler"
)

const webIndexHTML = `<!doctype html><div id="root"></div>`

// webBuild は React のビルド結果の代わりに使う。
var webBuild = fstest.MapFS{
	"index.html":         {Data: []byte(webIndexHTML)},
	"assets/index-a1.js": {Data: []byte("console.log(1)")},
}

func getWeb(h http.Handler, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

// assertNotFoundPage は、404 画面を表示する React の index.html が
// 404 ステータスで返されたことを確認する。
func assertNotFoundPage(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", cc)
	}
	if body := w.Body.String(); body != webIndexHTML {
		t.Errorf("body = %q, want index.html", body)
	}
}

func TestGetAssets_ServesFilesWithLongCache(t *testing.T) {
	w := getWeb(handler.New(handler.Deps{Web: webBuild}), "/assets/index-a1.js")

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("Content-Type = %q, want text/javascript", ct)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q", cc)
	}
	if body := w.Body.String(); body != "console.log(1)" {
		t.Errorf("body = %q", body)
	}
}

func TestGetAssets_ShowsNotFoundPageForMissingFilesAndDirectories(t *testing.T) {
	for _, path := range []string{"/assets/index-old.js", "/assets/"} {
		t.Run(path, func(t *testing.T) {
			assertNotFoundPage(t, getWeb(handler.New(handler.Deps{Web: webBuild}), path))
		})
	}
}

func TestGetUnknownPath_Returns500WhenWebIsNotBuilt(t *testing.T) {
	w := getWeb(handler.New(handler.Deps{Web: fstest.MapFS{}}), "/no-such-page")

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", w.Code)
	}
}
