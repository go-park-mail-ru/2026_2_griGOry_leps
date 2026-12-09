//go:build searchbench

package repository

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type searchRun struct {
	Top5   []string
	TimeUS []int64
}

type searchCase struct {
	Group    string
	Query    string
	Expected []string
	Postgres searchRun
	Elastic  searchRun
}

func measureSearch(t *testing.T, server *httptest.Server, query string) ([]string, int64) {
	t.Helper()
	path := server.URL + "/api/search?limit=5&q=" + url.QueryEscape(query)

	start := time.Now()
	resp, err := server.Client().Get(path)
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	us := time.Since(start).Microseconds()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(body))

	var page struct{ Items []struct{ Title string } }
	require.NoError(t, json.Unmarshal(body, &page))
	require.LessOrEqual(t, len(page.Items), 5)

	titles := make([]string, 0, len(page.Items))
	for _, item := range page.Items {
		titles = append(titles, item.Title)
	}
	return titles, us
}

func logSearchScore(t *testing.T, name string, cases []searchCase, pick func(searchCase) searchRun) {
	t.Helper()
	var hits, positives, empty, controls int
	var times []int64

	for _, c := range cases {
		run := pick(c)
		times = append(times, run.TimeUS...)

		if len(c.Expected) == 0 {
			controls++
			if len(run.Top5) == 0 {
				empty++
			}
			continue
		}

		positives++
		if slices.ContainsFunc(run.Top5, func(title string) bool {
			return slices.ContainsFunc(c.Expected, func(prefix string) bool {
				return strings.HasPrefix(title, prefix)
			})
		}) {
			hits++
		}
	}

	slices.Sort(times)
	t.Logf("%s: Hit@5=%d/%d, пустые контроли=%d/%d, p50=%.2f мс, p95=%.2f мс",
		name, hits, positives, empty, controls,
		float64(times[(len(times)-1)/2])/1000,
		float64(times[(95*len(times)+99)/100-1])/1000)
}

func TestCatalogSearchComparison(t *testing.T) {
	require.NotEmpty(t, os.Getenv("TEST_DATABASE_URL"), "задай TEST_DATABASE_URL для тестовой базы")
	db := newTestPool(t)
	for _, path := range []string{"../../db/seed_auth.sql", "../../db/seed_ads.sql"} {
		seed, err := os.ReadFile(path)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), string(seed))
		require.NoError(t, err)
	}

	pg := NewAdRepository(db)
	servers := []*httptest.Server{
		experimentServer(t, pg),
		experimentServer(t, newCatalogIndex(t, pg)),
	}

	file, err := os.Open("../../experiments/search/queries.tsv")
	require.NoError(t, err)
	defer file.Close()

	reader := csv.NewReader(file)
	reader.Comma = '\t'
	reader.FieldsPerRecord = 3
	rows, err := reader.ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 28) // Заголовок и 27 запросов.

	var cases []searchCase
	for _, row := range rows[1:] {
		c := searchCase{Group: row[0], Query: row[1]}
		if row[2] != "" {
			c.Expected = strings.Split(row[2], "|")
		}
		cases = append(cases, c)
	}

	// Два круга на прогрев, затем десять замеров каждого запроса.
	for round := 0; round < 12; round++ {
		for i := range cases {
			c := &cases[i]
			runs := []*searchRun{&c.Postgres, &c.Elastic}
			for turn := range servers {
				engine := (round + i + turn) % len(servers)
				titles, us := measureSearch(t, servers[engine], c.Query)
				if round >= 2 {
					run := runs[engine]
					run.Top5 = titles
					run.TimeUS = append(run.TimeUS, us)
				}
			}
		}
	}

	data, err := json.MarshalIndent(cases, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile("../../experiments/search/results.local.json", data, 0644))

	logSearchScore(t, "PostgreSQL", cases, func(c searchCase) searchRun { return c.Postgres })
	logSearchScore(t, "Elasticsearch", cases, func(c searchCase) searchRun { return c.Elastic })
}
