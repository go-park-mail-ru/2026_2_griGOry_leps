package suggestions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	adsv1 "github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/gen/ads/v1"
)

const mapping = `{
  "mappings": {
    "properties": {
      "id": {"type": "integer"},
      "title": {
        "type": "text",
        "index_prefixes": {"min_chars": 2, "max_chars": 12},
        "fields": {
          "key": {"type": "keyword", "normalizer": "lowercase"}
        }
      }
    }
  }
}`

func (s *Index) readIndex(ctx context.Context) (map[int32]hit, error) {
	const pageSize = 200
	known := make(map[int32]hit)
	query := map[string]any{
		"size":                pageSize,
		"sort":                []string{"id"},
		"seq_no_primary_term": true,
	}

	for {
		var page results
		if err := s.search(ctx, query, &page); err != nil {
			return nil, err
		}

		hits := page.Hits.Hits
		for _, h := range hits {
			known[h.Source.ID] = h
		}
		if len(hits) < pageSize {
			return known, nil
		}

		query["search_after"] = []int32{hits[len(hits)-1].Source.ID}
	}
}

func (s *Index) sync(ctx context.Context, ads adsv1.AdsServiceClient) error {
	status, err := s.call(ctx, http.MethodHead, "", "application/json", nil, nil)
	if status == http.StatusNotFound {
		_, err = s.call(ctx, http.MethodPut, "", "application/json", []byte(mapping), nil)
	}
	if err != nil {
		return err
	}

	known, err := s.readIndex(ctx)
	if err != nil {
		return err
	}

	var batch bytes.Buffer
	encoder := json.NewEncoder(&batch)

	flush := func() error {
		if batch.Len() == 0 {
			return nil
		}
		var result struct{ Errors bool }
		_, err := s.call(ctx, http.MethodPost, "/_bulk?refresh=wait_for",
			"application/x-ndjson", batch.Bytes(), &result)
		if err != nil {
			return err
		}
		if result.Errors {
			return fmt.Errorf("Elasticsearch failed to apply some suggestion updates")
		}
		batch.Reset()
		return nil
	}

	write := func(operation string, id int32, previous *hit, doc *document) error {
		meta := map[string]any{"_id": strconv.FormatInt(int64(id), 10)}
		if previous != nil {
			meta["if_seq_no"] = previous.Seq
			meta["if_primary_term"] = previous.Term
		}

		if err := encoder.Encode(map[string]any{operation: meta}); err != nil {
			return err
		}
		if doc != nil {
			if err := encoder.Encode(doc); err != nil {
				return err
			}
		}
		if batch.Len() >= 256*1024 {
			return flush()
		}
		return nil
	}

	cursor := ""
	for {
		pageCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		page, err := ads.SearchPublished(pageCtx, &adsv1.SearchRequest{
			Limit:  60,
			Cursor: cursor,
		})
		cancel()
		if err != nil {
			return err
		}

		for _, card := range page.Items {
			id := card.GetId()
			doc := document{
				ID:    id,
				Title: strings.Join(strings.Fields(card.GetTitle()), " "),
			}
			previous, exists := known[id]
			delete(known, id)

			if exists && previous.Source == doc {
				continue
			}
			if exists {
				err = write("index", id, &previous, &doc)
			} else {
				err = write("create", id, nil, &doc)
			}
			if err != nil {
				return err
			}
		}

		if page.NextCursor == "" {
			break
		}
		if page.NextCursor == cursor {
			return fmt.Errorf("ads returned a repeated cursor")
		}
		cursor = page.NextCursor
	}

	for id, previous := range known {
		if err := write("delete", id, &previous, nil); err != nil {
			return err
		}
	}
	return flush()
}

func (s *Index) Run(ctx context.Context, ads adsv1.AdsServiceClient) {
	for ctx.Err() == nil {
		if err := s.sync(ctx, ads); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "sync search suggestions", "err", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}
