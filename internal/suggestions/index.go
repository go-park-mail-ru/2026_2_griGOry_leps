package suggestions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Index struct {
	url    string
	client *http.Client
}

func New(host string) *Index {
	return &Index{
		url:    strings.TrimRight(host, "/") + "/goget-title-suggestions-v1",
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *Index) call(ctx context.Context, method, path, contentType string, body []byte, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, s.url+path, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", contentType)

	resp, err := s.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode/100 != 2 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return resp.StatusCode, fmt.Errorf("Elasticsearch %s %s: %d %s", method, path, resp.StatusCode, detail)
	}

	if out != nil {
		err = json.NewDecoder(resp.Body).Decode(out)
	} else {
		_, err = io.Copy(io.Discard, resp.Body)
	}
	return resp.StatusCode, err
}

func (s *Index) search(ctx context.Context, query map[string]any, out any) error {
	data, err := json.Marshal(query)
	if err != nil {
		return err
	}
	_, err = s.call(ctx, http.MethodPost, "/_search", "application/json", data, out)
	return err
}

type document struct {
	ID    int32  `json:"id"`
	Title string `json:"title"`
}

type hit struct {
	Source document `json:"_source"`
	Seq    int64    `json:"_seq_no"`
	Term   int64    `json:"_primary_term"`
}

type results struct {
	Hits struct{ Hits []hit }
}

func (s *Index) Suggest(ctx context.Context, q string) ([]string, error) {
	var found results
	err := s.search(ctx, map[string]any{
		"size":    5,
		"_source": []string{"title"},
		"query": map[string]any{
			"match_bool_prefix": map[string]any{
				"title": map[string]string{
					"query":    q,
					"operator": "and",
				},
			},
		},
		"collapse": map[string]string{"field": "title.key"},
		"sort":     []string{"_score", "title.key", "id"},
	}, &found)
	if err != nil {
		return nil, err
	}

	titles := make([]string, 0, len(found.Hits.Hits))
	for _, h := range found.Hits.Hits {
		titles = append(titles, h.Source.Title)
	}
	return titles, nil
}
