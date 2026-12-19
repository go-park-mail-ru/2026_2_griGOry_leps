//go:build searchbench

package repository

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	"github.com/stretchr/testify/require"
)

const searchMapping = `{
  "settings": {
    "number_of_shards": 1,
    "number_of_replicas": 0,
    "analysis": {
      "filter": {
        "ru_stem": {"type": "stemmer", "language": "russian"},
        "aliases": {
          "type": "synonym_graph",
          "synonyms": [
            "ноутбук, лэптоп",
            "рюкзак, ранец",
            "приставка, консоль, playstation",
            "велосипед, велик"
          ]
        }
      },
      "analyzer": {
        "catalog": {
          "tokenizer": "standard",
          "filter": ["lowercase", "ru_stem"]
        },
        "catalog_query": {
          "tokenizer": "standard",
          "filter": ["lowercase", "ru_stem", "aliases"]
        }
      }
    }
  },
  "mappings": {
    "dynamic": false,
    "properties": {
      "ID": {"type": "integer"},
      "Title": {"type": "text", "analyzer": "catalog", "search_analyzer": "catalog_query"},
      "Description": {"type": "text", "analyzer": "catalog", "search_analyzer": "catalog_query"}
    }
  }
}`

type searchDocumentStore struct {
	*AdRepository
	client   *http.Client
	indexURL string
}

func (s searchDocumentStore) request(ctx context.Context, method, suffix string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, s.indexURL+suffix, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: %s", method, suffix, data)
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

func newCatalogIndex(t *testing.T, pg *AdRepository) searchDocumentStore {
	t.Helper()

	cards, total, err := pg.List(t.Context(), domain.AdFilter{Limit: 60})
	require.NoError(t, err)
	require.Len(t, cards, total)
	require.NotZero(t, total, "тестовый каталог пуст")

	host := os.Getenv("ELASTICSEARCH_URL")
	if host == "" {
		host = "http://127.0.0.1:9200"
	}
	client := &http.Client{Timeout: 10 * time.Second}
	t.Cleanup(client.CloseIdleConnections)

	index := searchDocumentStore{
		AdRepository: pg,
		client:       client,
		indexURL:     strings.TrimRight(host, "/") + "/goget-searchbench-" + strings.ToLower(rand.Text()),
	}
	require.NoError(t, index.request(t.Context(), "PUT", "", []byte(searchMapping), nil))

	t.Cleanup(func() {
		if err := index.request(context.Background(), "DELETE", "", nil, nil); err != nil {
			t.Errorf("удаление тестового индекса: %v", err)
		}
	})

	for _, card := range cards {
		data, err := json.Marshal(card)
		require.NoError(t, err)
		path := "/_doc/" + strconv.Itoa(int(card.ID))
		require.NoError(t, index.request(t.Context(), "PUT", path, data, nil))
	}

	require.NoError(t, index.request(t.Context(), "POST", "/_refresh", nil, nil))

	var result struct{ Count int }
	require.NoError(t, index.request(t.Context(), "GET", "/_count", nil, &result))
	require.Equal(t, total, result.Count)
	t.Logf("PostgreSQL: %d, Elasticsearch: %d", total, result.Count)
	return index
}

func TestCatalogSearchIndex(t *testing.T) {
	db := newTestPool(t)
	for _, path := range []string{"../../db/seed_auth.sql", "../../db/seed_ads.sql"} {
		seed, err := os.ReadFile(path)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), string(seed))
		require.NoError(t, err)
	}

	index := newCatalogIndex(t, NewAdRepository(db))
	server := experimentServer(t, index)

	query := "гиттара"
	path := "/api/search?limit=5&q=" + url.QueryEscape(query)
	resp, err := server.Client().Get(server.URL + path)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var page struct {
		Items []struct{ Title string }
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&page))
	require.NotEmpty(t, page.Items)
	require.Equal(t, "Гитара акустическая Yamaha F310", page.Items[0].Title)
	t.Logf("%s → %s", query, page.Items[0].Title)
}

func (s searchDocumentStore) List(ctx context.Context, f domain.AdFilter) ([]domain.Ad, int, error) {
	match := map[string]any{
		"query":     f.Query,
		"fields":    []string{"Title^3", "Description"},
		"operator":  "and",
		"fuzziness": "AUTO",
	}
	body, err := json.Marshal(map[string]any{
		"query":            map[string]any{"multi_match": match},
		"size":             f.Limit,
		"from":             f.Offset,
		"track_total_hits": true,
		"sort":             []string{"_score", "ID"},
	})
	if err != nil {
		return nil, 0, err
	}

	var response struct {
		Hits struct {
			Total struct{ Value int }
			Hits  []struct {
				Source domain.Ad `json:"_source"`
			}
		}
	}
	if err := s.request(ctx, "POST", "/_search", body, &response); err != nil {
		return nil, 0, err
	}

	items := make([]domain.Ad, 0, len(response.Hits.Hits))
	for _, hit := range response.Hits.Hits {
		items = append(items, hit.Source)
	}
	return items, response.Hits.Total.Value, nil
}
