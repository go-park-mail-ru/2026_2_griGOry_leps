// Command report verifies k6 results and prints a Markdown table.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type series struct {
	Phase string
	VUs   int
}

type summary struct {
	series
	Requests, HTTPErrors, Invalid int
	Seconds, RPS                  float64
	MS                            map[string]float64
}

type rawReport struct {
	State   struct{ TestRunDurationMs float64 }
	Metrics map[string]struct{ Values map[string]float64 }
}

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 {
		log.Fatal("usage: go run ./perf_test/report OUTPUT")
	}
	table, err := report(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(table)
}

func report(dir string) (string, error) {
	counts, err := os.ReadFile(filepath.Join(dir, "counts.txt"))
	if err != nil {
		return "", err
	}
	var rows, sellers, minRows, maxRows, active, remaining int
	_, err = fmt.Sscanf(string(counts), "moderation|sellers|min|max\n%d|%d|%d|%d\nactive=%d\nremaining=%d", &rows, &sellers, &minRows, &maxRows, &active, &remaining)
	if err != nil || rows <= 0 || sellers != 100 || minRows != maxRows || minRows*sellers != rows || active != rows*9/10 || remaining != rows-active {
		return "", errors.New("inconsistent database counts")
	}
	stages := []string{"mine_before", "mine_10", "mine_status", "mine_rollback"}
	expected := []series{{"create", 16}}
	for _, stage := range stages {
		expected = append(expected, series{stage + "_warm", 8})
		for _, vus := range []int{1, 8, 32} {
			expected = append(expected, series{stage, vus})
		}
		expected = append(expected, series{stage + "_moderation", 8})
	}
	data, err := os.ReadFile(filepath.Join(dir, "summary.jsonl"))
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != len(expected) {
		return "", fmt.Errorf("expected %d series, got %d", len(expected), len(lines))
	}
	var table strings.Builder
	table.WriteString("| Этап | VU | Запросы | Время, с | RPS | p50, мс | p95, мс | p99, мс |\n|---|---:|---:|---:|---:|---:|---:|---:|\n")
	for i, want := range expected {
		var r summary
		if err := json.Unmarshal([]byte(lines[i]), &r); err != nil {
			return "", fmt.Errorf("summary line %d: %w", i+1, err)
		}
		if r.series != want {
			return "", fmt.Errorf("expected %s with %d VUs on line %d", want.Phase, want.VUs, i+1)
		}
		path := filepath.Join(dir, fmt.Sprintf("%s-%d.json", r.Phase, r.VUs))
		rate, err := r.verify(path, rows)
		if err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		if !strings.HasSuffix(r.Phase, "_warm") {
			fmt.Fprintf(&table, "| %s | %d | %d | %.3f | %.2f | %.2f | %.2f | %.2f |\n", r.Phase, r.VUs, r.Requests, r.Seconds, rate, r.MS["med"], r.MS["p(95)"], r.MS["p(99)"])
		}
	}
	return table.String(), nil
}

func (r summary) verify(path string, rows int) (float64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var raw rawReport
	if err := json.Unmarshal(data, &raw); err != nil {
		return 0, err
	}
	m := raw.Metrics
	count := m["http_reqs"].Values["count"]
	failed, hasRate := m["http_req_failed"].Values["rate"]
	fails, hasFails := m["checks"].Values["fails"]
	if count <= 0 || count != float64(r.Requests) || count != m["checks"].Values["passes"] ||
		!hasRate || failed != 0 || !hasFails || fails != 0 || r.Invalid != 0 || r.HTTPErrors != 0 ||
		(r.Phase == "create" && r.Requests != rows) {
		return 0, errors.New("failed checks or inconsistent request counts")
	}
	seconds := raw.State.TestRunDurationMs / 1000
	if seconds <= 0 || math.Abs(seconds-r.Seconds) > 1e-6 {
		return 0, errors.New("inconsistent duration")
	}
	rate := count / seconds
	if math.Abs(rate-r.RPS) > 0.01 || !maps.Equal(m["http_req_duration"].Values, r.MS) {
		return 0, errors.New("inconsistent metrics")
	}
	for _, key := range []string{"med", "p(95)", "p(99)"} {
		if _, ok := r.MS[key]; !ok {
			return 0, fmt.Errorf("missing %s", key)
		}
	}
	return rate, nil
}
