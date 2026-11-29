//go:build ignore

// Run from the repository root: go run ./scripts/test-coverage.go
package main

import (
	"fmt"
	"os"
	"os/exec"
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

	for _, args := range [][]string{
		{"test", "-count=1", "-tags=integration", "-coverpkg=./...", "-coverprofile=coverage.out", "./..."},
		{"tool", "cover", "-func=coverage.out"},
		{"tool", "cover", "-html=coverage.out", "-o", "coverage.html"},
	} {
		cmd := exec.Command("go", args...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	fmt.Println("Отчёт по строкам: coverage.html")
}
