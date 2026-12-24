package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

func (b *bench) save(name, data string) error {
	return os.WriteFile(filepath.Join(b.out, name+".txt"), []byte(data+"\n"), 0644)
}

func (b *bench) require(query, want string) error {
	got, err := b.sql("ads", query)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%s: expected %q, got %q", query, want, got)
	}
	return nil
}

func (b *bench) measure(smoke bool) error {
	log, err := os.Create(filepath.Join(b.out, "summary.jsonl"))
	if err != nil {
		return err
	}
	defer log.Close()
	load := func(phase string, clients int, duration string) error {
		report := filepath.Join(b.out, fmt.Sprintf("%s-%d.json", phase, clients))
		cmd := b.command("k6", "run", "--quiet", filepath.Join(b.dir, "load.js"))
		cmd.Env = append(cmd.Env, "PHASE="+phase, "CLIENTS="+strconv.Itoa(clients), "DURATION="+duration, "REPORT="+report)
		cmd.Stdout = io.MultiWriter(os.Stdout, log)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("k6 %s (%d VUs): %w", phase, clients, err)
		}
		return nil
	}
	if err := load("create", 16, "0s"); err != nil {
		return err
	}
	return b.mine(smoke, load)
}
