package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

func NewPool(ctx context.Context, url string) (*sql.DB, error) {
	if url == "" {
		return nil, errors.New("database URL is required")
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.Tracer = queryLogger{}

	maxConns := max(4, runtime.NumCPU())
	if value, ok := os.LookupEnv("DB_POOL_MAX"); ok {
		maxConns, err = strconv.Atoi(value)
		if err != nil || maxConns < 1 {
			return nil, errors.New("DB_POOL_MAX must be a positive integer")
		}
	}
	pool := stdlib.OpenDB(*cfg)
	pool.SetMaxOpenConns(maxConns)
	pool.SetMaxIdleConns(maxConns)
	pool.SetConnMaxLifetime(time.Hour)
	pool.SetConnMaxIdleTime(30 * time.Minute)
	var role string
	if err := pool.QueryRowContext(ctx, "SELECT current_user").Scan(&role); err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	slog.InfoContext(ctx, "database connected", "current_user", role)
	return pool, nil
}

// queryLogger пишет каждый запрос к базе в лог с request_id из контекста.
// Аргументы запроса не логируются: среди них бывают хеши паролей.
type queryLogger struct{}

type queryStartKey struct{}

type queryStart struct {
	sql string
	at  time.Time
}

func (queryLogger) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, queryStartKey{}, queryStart{sql: data.SQL, at: time.Now()})
}

func (queryLogger) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	start, _ := ctx.Value(queryStartKey{}).(queryStart)
	attrs := []any{
		"sql", strings.Join(strings.Fields(start.sql), " "),
		"duration_ms", float64(time.Since(start.at).Microseconds()) / 1000,
		"rows", data.CommandTag.RowsAffected(),
	}
	if data.Err != nil {
		slog.WarnContext(ctx, "db query failed", append(attrs, "err", data.Err)...)
		return
	}
	slog.DebugContext(ctx, "db query", attrs...)
}
