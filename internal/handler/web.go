package handler

import (
	"io/fs"
	"log"
	"net/http"
)

// serveWeb は React の index.html を status で返す。どの画面を表示するかは、
// React が URL を見て決める。
func (h *Handler) serveWeb(w http.ResponseWriter, status int) {
	html, err := fs.ReadFile(h.web, "index.html")
	if err != nil {
		log.Printf("read index.html error (is web/ built?): %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// 長くキャッシュすると、更新後も古い /assets/ のファイル名を参照し続ける。
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	if _, err := w.Write(html); err != nil {
		log.Printf("write response error: %v", err)
	}
}

// notFound は 404 画面を表示する。URL はそのままでリダイレクトはしない。
// 定義されていない GET パスのハンドラとしても使う。
func (h *Handler) notFound(w http.ResponseWriter, _ *http.Request) {
	h.serveWeb(w, http.StatusNotFound)
}

// handleAsset は、内容が変わるとファイル名も変わるビルド済みのファイルを返す。
func (h *Handler) handleAsset(w http.ResponseWriter, r *http.Request) {
	name := "assets/" + r.PathValue("file")
	// ServeFileFS に任せると、フォルダではファイルの一覧が表示される。
	if info, err := fs.Stat(h.web, name); err != nil || info.IsDir() {
		h.notFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFileFS(w, r, h.web, name)
}
