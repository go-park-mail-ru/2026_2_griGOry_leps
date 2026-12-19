//go:build ignore

// Run from the repository root: go run ./scripts/test-coverage.go
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"

	"github.com/joho/godotenv"
)

func main() {
	if strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")) == "" {
		values, err := godotenv.Read(".env")
		if err != nil || strings.TrimSpace(values["TEST_DATABASE_URL"]) == "" {
			fmt.Fprintln(os.Stderr, "Задайте TEST_DATABASE_URL в окружении или в .env для интеграционных тестов.")
			os.Exit(1)
		}
		if err := os.Setenv("TEST_DATABASE_URL", values["TEST_DATABASE_URL"]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	if err := coverage(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Отчёт по строкам: coverage.html")
}

func coverage() error {
	tmp, err := os.CreateTemp("", "goget-coverage-*.out")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		return err
	}

	if err := runGo("test", "-count=1", "-tags=integration", "-coverpkg=./...", "-coverprofile="+tmp.Name(), "./..."); err != nil {
		return err
	}
	raw, err := os.ReadFile(tmp.Name())
	if err != nil {
		return err
	}
	var profile strings.Builder
	for line := range strings.Lines(string(raw)) {
		filename, _, found := strings.Cut(line, ":")
		if !found {
			return fmt.Errorf("invalid coverage record: %q", line)
		}
		base := path.Base(filename)
		if strings.HasSuffix(base, "_easyjson.go") || strings.HasSuffix(base, ".pb.go") ||
			strings.HasPrefix(base, "mock_") || strings.HasSuffix(base, "_mock.go") ||
			strings.Contains(filename, "/mocks/") || strings.Contains(filename, "/mock/") || strings.Contains(filename, "/internal/gen/") {
			continue
		}
		profile.WriteString(line)
	}
	if err := os.WriteFile("coverage.out", []byte(profile.String()), 0644); err != nil {
		return err
	}
	if err := runGo("tool", "cover", "-func=coverage.out"); err != nil {
		return err
	}
	return runGo("tool", "cover", "-html=coverage.out", "-o", "coverage.html")
}

func runGo(args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
