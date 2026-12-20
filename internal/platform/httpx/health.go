package httpx

import (
	"log/slog"
	"net/http"
)

type healthResponse struct {
	Status string `json:"status"`
}

// Healthz отдаёт liveness-ответ всем сервисам.
func Healthz(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := WriteJSON(w, http.StatusOK, healthResponse{Status: "ok"}); err != nil {
			logger.Error("write health response", "request_id", RequestIDFromContext(r.Context()), "err", err)
		}
	}
}
