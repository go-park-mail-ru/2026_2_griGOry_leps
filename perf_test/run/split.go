package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Build an alternate repository for the experiment without editing the checkout.
func (b *bench) splitOverlay() (string, error) {
	repo := filepath.Join(b.dir, "..", "internal", "repository")
	source := filepath.Join(repo, "ad_repo.go")
	data, err := os.ReadFile(source)
	if err != nil {
		return "", err
	}
	old := "rows, err = tx.QueryContext(ctx, listMyAdsQuery, f.UserID, f.Status, f.Limit, f.Offset)"
	queries, err := os.ReadFile(filepath.Join(repo, "ad_repo_queries.go"))
	if err != nil {
		return "", err
	}
	const filter = "($2::text='' OR a.status=$2)"
	if strings.Count(string(queries), filter) != 1 {
		return "", fmt.Errorf("unexpected my listings predicate")
	}
	variant := strings.Replace(string(queries), filter, "a.status=$2", 1)
	_, body, ok := strings.Cut(variant, "const listMyAdsQuery = ")
	if !ok {
		return "", fmt.Errorf("missing listMyAdsQuery")
	}
	replacement := "query := listMyAdsQuery\n\t\tif f.Status != \"\" {\n\t\t\tquery = " + strings.TrimSpace(body) + "\n\t\t}\n\t\trows, err = tx.QueryContext(ctx, query, f.UserID, f.Status, f.Limit, f.Offset)"
	if strings.Count(string(data), old) != 1 {
		return "", fmt.Errorf("unexpected ListByUser implementation")
	}
	target := filepath.Join(b.work, "ad_repo.go")
	if err := os.WriteFile(target, []byte(strings.Replace(string(data), old, replacement, 1)), 0600); err != nil {
		return "", err
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {source: target}})
	if err != nil {
		return "", err
	}
	path := filepath.Join(b.work, "overlay.json")
	return path, os.WriteFile(path, overlay, 0600)
}
