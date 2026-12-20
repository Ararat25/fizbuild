package httpx

import (
	"encoding/json"
	"net/http"
)

type errorEnvelope struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// WriteJSON пишет JSON-ответ с заданным статусом.
func WriteJSON(w http.ResponseWriter, status int, value any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(value)
}

// WriteError пишет ошибку в едином формате API.
func WriteError(w http.ResponseWriter, status int, code, message string, details any) error {
	return WriteJSON(w, status, errorEnvelope{
		Error: errorPayload{
			Code:    code,
			Message: message,
			Details: details,
		},
	})
}
