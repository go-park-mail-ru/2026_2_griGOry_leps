package delivery

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/mailru/easyjson"
)

func writeJSON(ctx context.Context, w http.ResponseWriter, status int, value easyjson.Marshaler) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	data, err := easyjson.Marshal(value)
	if err == nil {
		_, err = w.Write(append(data, '\n'))
	}
	if err != nil {
		slog.ErrorContext(ctx, "write json response", "err", err)
	}
}

func writeError(ctx context.Context, w http.ResponseWriter, status int, message string) {
	writeJSON(ctx, w, status, stringResponse{"error": message})
}

func writeFieldError(ctx context.Context, w http.ResponseWriter, status int, field, message string) {
	writeJSON(ctx, w, status, stringResponse{"error": message, "field": field})
}
