package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

// Каждый тест получает отдельную схему и реальные таблицы из миграций обоих сервисов:
// сервисные базы без межсервисных внешних ключей в одной тестовой схеме образуют прежнюю общую схему.
func newTestPool(t *testing.T) *sql.DB {
	t.Helper()
	return newSchemaPool(t, "auth", "ads")
}

// newSchemaPool создаёт отдельную схему и применяет к ней миграции из каталогов migrations/<dir>.
func newSchemaPool(t *testing.T, dirs ...string) *sql.DB {
	t.Helper()
	return newSchemaPoolAt(t, nil, dirs...)
}

func newSchemaPoolAt(t *testing.T, versions map[string]int, dirs ...string) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("integration test requires TEST_DATABASE_URL")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	adminCfg, err := pgx.ParseConfig(dsn)
	require.NoError(t, err)
	admin := stdlib.OpenDB(*adminCfg)
	err = admin.PingContext(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })

	var token [8]byte
	_, err = rand.Read(token[:])
	require.NoError(t, err)
	schema := pgx.Identifier{"repo_test_" + hex.EncodeToString(token[:])}.Sanitize()
	_, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE")
		require.NoError(t, err)
	})

	cfg, err := pgx.ParseConfig(dsn)
	require.NoError(t, err)
	cfg.RuntimeParams["search_path"] = schema
	cfg.RuntimeParams["statement_timeout"] = "5000"
	pool := stdlib.OpenDB(*cfg)
	err = pool.PingContext(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })

	for _, dir := range dirs {
		files, err := filepath.Glob("../../migrations/" + dir + "/*.sql")
		require.NoError(t, err)
		require.NotEmpty(t, files, dir)
		sort.Slice(files, func(i, j int) bool { return migrationNumber(t, files[i]) < migrationNumber(t, files[j]) })
		for i := 1; i < len(files); i++ {
			require.NotEqual(t, migrationNumber(t, files[i-1]), migrationNumber(t, files[i]),
				"duplicate migration version: %s and %s", files[i-1], files[i])
		}
		for _, file := range files {
			if latest, limited := versions[dir]; limited && migrationNumber(t, file) > latest {
				break
			}
			migration, err := os.ReadFile(file)
			require.NoError(t, err)
			up, _, ok := strings.Cut(string(migration), "-- +goose Down")
			require.True(t, ok, file)
			_, err = pool.ExecContext(ctx, up)
			require.NoError(t, err, file)
		}
	}
	return pool
}

func migrationNumber(t *testing.T, file string) int {
	t.Helper()
	prefix, _, _ := strings.Cut(filepath.Base(file), "_")
	n, err := strconv.Atoi(prefix)
	require.NoError(t, err, file)
	return n
}

type repoMockConverter struct{}

func (repoMockConverter) ConvertValue(v any) (driver.Value, error) {
	switch v.(type) {
	case []int32, []string, []time.Time:
		return v, nil
	}
	return driver.DefaultParameterConverter.ConvertValue(v)
}

func newSQLMock(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(
		sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual),
		sqlmock.ValueConverterOption(repoMockConverter{}),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	t.Cleanup(func() { require.NoError(t, mock.ExpectationsWereMet()) })
	return db, mock
}

// emptyDirectory — справочник пользователей для тестов репозиториев: карточка есть у любого ID, поля пустые.
type emptyDirectory struct{}

func (emptyDirectory) Users(_ context.Context, ids []int32) (map[int32]domain.UserCard, error) {
	cards := make(map[int32]domain.UserCard, len(ids))
	for _, id := range ids {
		cards[id] = domain.UserCard{ID: id}
	}
	return cards, nil
}
