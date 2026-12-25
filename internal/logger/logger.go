package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

type ctxKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// New возвращает JSON-логгер, который добавляет request_id из контекста
// в каждую запись, вызванную через *Context-методы.
func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(contextHandler{slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level, ReplaceAttr: safeAttribute})})
}

func ParseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return slog.LevelInfo
}

type contextHandler struct {
	slog.Handler
}

func (h contextHandler) Handle(ctx context.Context, record slog.Record) error {
	if id := RequestID(ctx); id != "" {
		record.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, record)
}

func (h contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return contextHandler{h.Handler.WithAttrs(attrs)}
}

func (h contextHandler) WithGroup(name string) slog.Handler {
	return contextHandler{h.Handler.WithGroup(name)}
}

func safeAttribute(groups []string, a slog.Attr) slog.Attr {
	for _, group := range groups {
		if sensitiveKey(group) {
			return slog.String(a.Key, "[redacted]")
		}
	}
	if sensitiveKey(a.Key) {
		return slog.Attr{}
	}
	switch strings.ToLower(a.Key) {
	case "err", "error", "panic":
		return slog.String(a.Key+"_type", fmt.Sprintf("%T", a.Value.Any()))
	}
	if err, ok := a.Value.Any().(error); ok {
		return slog.String(a.Key+"_type", fmt.Sprintf("%T", err))
	}
	return a
}

func sensitiveKey(key string) bool {
	key = strings.ToLower(key)
	switch key {
	case "cfg", "config", "configuration", "authorization", "cookie", "set-cookie", "headers", "body", "sql", "dsn", "link", "referer", "address":
		return true
	}
	return strings.HasPrefix(key, "smtp") || strings.HasSuffix(key, "password") ||
		strings.HasSuffix(key, "secret") || strings.HasSuffix(key, "token") || strings.HasSuffix(key, "url")
}
