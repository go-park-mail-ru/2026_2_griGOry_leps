// Command run starts a disposable Linux benchmark from the backend root.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const host = "127.0.0.1"

type bench struct {
	ctx            context.Context
	work, dir, out string
	env            []string
	rows           int
}

func main() {
	log.SetFlags(0)
	smoke := flag.Bool("smoke", false, "use 3000 listings and one-second read series")
	split := flag.Bool("split", false, "use a separate SQL query for the status tab in a temporary build")

	flag.Usage = func() { fmt.Fprintln(os.Stderr, "usage: go run ./perf_test/run [flags] OUTPUT"); flag.PrintDefaults() }
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, flag.Arg(0), *smoke, *split); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, output string, smoke, split bool) (err error) {
	dir, err := filepath.Abs("perf_test")
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "load.js")); err != nil {
		return fmt.Errorf("run from backend root: %w", err)
	}
	for _, tool := range []string{"go", "k6", "initdb", "pg_ctl", "psql"} {
		if _, err := exec.LookPath(tool); err != nil {
			return err
		}
	}
	out, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(out), 0755); err != nil {
		return err
	}
	if err = os.Mkdir(out, 0755); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp(home, "goget-perf-")
	if err != nil {
		return err
	}
	b := bench{ctx: ctx, work: work, dir: dir, out: out, rows: 100000}
	if smoke {
		b.rows = 3000
	}
	defer func() {
		if _, e := os.Stat(filepath.Join(work, "data", "postmaster.pid")); !errors.Is(e, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("check PostgreSQL before removing %s", work))
			return
		}
		err = errors.Join(err, os.RemoveAll(work))
	}()
	for _, name := range []string{"auth", "ads"} {
		args := []string{"build", "-buildvcs=false"}
		if split && name == "ads" {
			path, err := b.splitOverlay()
			if err != nil {
				return err
			}
			args = append(args, "-overlay", path)
			if err := b.save("variant", "Separate SQL for status filter: a.status=$2"); err != nil {
				return err
			}
		}
		cmd := exec.CommandContext(ctx, "go", append(args, "-o", filepath.Join(work, name), "./cmd/"+name)...)
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("build %s: %w", name, err)
		}
	}
	ports, err := reservePorts()
	if err != nil {
		return err
	}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "PG") && !strings.HasPrefix(v, "K6_") {
			b.env = append(b.env, v)
		}
	}
	for key, value := range ports {
		b.env = append(b.env, key+"="+value)
	}
	password := rand.Text()
	b.env = append(b.env, "PGHOST="+host, "PGUSER=bench", "PGPASSWORD="+password, "PGCLIENTENCODING=UTF8",
		"CSRF_SECRET="+rand.Text(), "LOG_LEVEL=error", "SMTP_HOST=", "K6_NO_USAGE_REPORT=true",
		"ROWS="+strconv.Itoa(b.rows), "CREDS="+filepath.Join(work, "sessions.json"))
	for _, name := range []string{"auth", "ads"} {
		b.env = append(b.env, strings.ToUpper(name)+"_DATABASE_URL=postgres://bench:"+password+"@"+host+":"+ports["PGPORT"]+"/"+name+"?sslmode=disable")
	}
	if err := os.WriteFile(filepath.Join(work, "pw"), []byte(password+"\n"), 0600); err != nil {
		return err
	}
	if err := b.command("initdb", "-D", "data", "-U", "bench", "-A", "scram-sha-256", "--pwfile=pw", "--locale=C", "-E", "UTF8").Run(); err != nil {
		return fmt.Errorf("initdb: %w", err)
	}
	// Let pg_ctl finish starting even on cancellation so cleanup can stop the server.
	ctl := func(args ...string) error {
		cmd := exec.Command("pg_ctl", append([]string{"-D", "data", "-w"}, args...)...)
		cmd.Env, cmd.Dir, cmd.Stderr = b.env, work, os.Stderr
		return cmd.Run()
	}
	if err := ctl("start", "-o", "-h "+host+" -p "+ports["PGPORT"]+" -k .", "-l", "pg.log"); err != nil {
		data, _ := os.ReadFile(filepath.Join(work, "pg.log"))
		return fmt.Errorf("pg_ctl start: %w: %s", err, data)
	}
	defer func() { err = errors.Join(err, ctl("stop", "-m", "fast")) }()
	if err := b.seed(); err != nil {
		return err
	}
	for _, name := range []string{"auth", "ads"} {
		cmd := b.command(filepath.Join(work, name))
		if err := cmd.Start(); err != nil {
			return err
		}
		defer func() {
			_ = cmd.Process.Signal(syscall.SIGTERM)
			timer := time.AfterFunc(5*time.Second, func() { _ = cmd.Process.Kill() })
			defer timer.Stop()
			_ = cmd.Wait()
		}()
		if err := waitReady(ctx, ports[strings.ToUpper(name)+"_PORT"]); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if err := b.sessions(ports["ADS_PORT"]); err != nil {
		return err
	}
	return b.measure(smoke)
}

func (b *bench) command(name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(b.ctx, name, args...)
	cmd.Env, cmd.Dir, cmd.Stderr = b.env, b.work, os.Stderr
	return cmd
}

// Keep the listeners open until all five distinct ports have been selected.
func reservePorts() (map[string]string, error) {
	ports := make(map[string]string)
	for _, key := range []string{"PGPORT", "AUTH_PORT", "ADS_PORT", "AUTH_GRPC_ADDR", "ADS_GRPC_ADDR"} {
		l, err := net.Listen("tcp", host+":0")
		if err != nil {
			return nil, err
		}
		defer l.Close()
		ports[key] = strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
		if strings.HasSuffix(key, "_ADDR") {
			ports[key] = l.Addr().String()
		}
	}
	return ports, nil
}

func waitReady(ctx context.Context, port string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var d net.Dialer
	for {
		conn, err := d.DialContext(ctx, "tcp", host+":"+port)
		if err == nil {
			return conn.Close()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
