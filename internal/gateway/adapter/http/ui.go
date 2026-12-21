package http

import (
	_ "embed"
	nethttp "net/http"

	"github.com/Ararat25/fizbuild/internal/platform/httpx"
)

//go:embed ui.html
var uiPage []byte

func (h *Handler) serveUI(w nethttp.ResponseWriter, r *nethttp.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(uiPage); err != nil {
		h.logger.Error("write ui", "request_id", httpx.RequestIDFromContext(r.Context()), "err", err)
	}
}
