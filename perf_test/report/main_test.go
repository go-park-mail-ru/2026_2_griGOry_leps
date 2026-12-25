package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSavedRuns(t *testing.T) {
	for _, name := range []string{"migration10", "split"} {
		t.Run(name, func(t *testing.T) {
			table, err := report(filepath.Join("..", name))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(table, "_warm") || !strings.Contains(table, "| create | 16 | 100000 |") ||
				!strings.Contains(table, "| mine_10 | 32 |") ||
				!strings.Contains(table, "| mine_rollback_moderation |") {
				t.Fatalf("unexpected table:\n%s", table)
			}
		})
	}
}

func TestRejectIncompleteRun(t *testing.T) {
	dir := t.TempDir()
	for _, file := range []string{"counts.txt", "summary.jsonl"} {
		data, err := os.ReadFile(filepath.Join("..", "migration10", file))
		if err != nil {
			t.Fatal(err)
		}
		if file == "summary.jsonl" {
			data = []byte(strings.SplitN(string(data), "\n", 2)[0])
		}
		if err := os.WriteFile(filepath.Join(dir, file), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if table, err := report(dir); err == nil || table != "" || !strings.Contains(err.Error(), "series") {
		t.Fatalf("expected incomplete series error, got %q, %v", table, err)
	}
}
