package handler

import (
	"io/fs"
	"log"
	"net/http"
)

// notFound は React の index.html を返し、404 画面を表示する。URL はそのままで
// リダイレクトはしない。定義されていない GET パスのハンドラとしても使う。
func (h *Handler) notFound(w http.ResponseWriter, _ *http.Request) {
	html, err := fs.ReadFile(h.web, "index.html")
	if err != nil {
		log.Printf("read index.html error (is web/ built?): %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// 長くキャッシュすると、更新後も古い /assets/ のファイル名を参照し続ける。
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusNotFound)
	if _, err := w.Write(html); err != nil {
		log.Printf("write response error: %v", err)
	}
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
