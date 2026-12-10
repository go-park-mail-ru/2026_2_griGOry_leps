package delivery

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/mailru/easyjson"
)

func writeJSON(ctx context.Context, w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	var err error
	if generated, ok := value.(easyjson.Marshaler); ok {
		var data []byte
		data, err = easyjson.Marshal(generated)
		if err == nil {
			_, err = w.Write(append(data, '\n'))
		}
	} else {
		err = json.NewEncoder(w).Encode(value)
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
