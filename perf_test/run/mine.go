package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Leave the oldest tenth in moderation. Each batch shares an update time,
// so the ID tie-breaker matters even when many rows have the same timestamp.
func (b *bench) seedMine() error {
	size := b.rows / 100
	counts := fmt.Sprintf("%d|100|%d|%d", b.rows, size, size)
	if err := b.require(`SELECT count(*),count(DISTINCT user_id),min(n),max(n)
 FROM (SELECT user_id,count(*) OVER(PARTITION BY user_id) n FROM ad WHERE status='moderation') t;`, counts); err != nil {
		return err
	}
	if err := b.require("SELECT count(DISTINCT ad_id) FROM ad_image;", fmt.Sprint(b.rows)); err != nil {
		return err
	}
	for i := 1; i < 10; i++ {
		if _, err := b.sql("ads", fmt.Sprintf(`UPDATE ad SET status='active',published_at=now()
 FROM ad_image WHERE ad.id=ad_image.ad_id AND image_id>%d AND image_id<=%d;`, i*b.rows/10, (i+1)*b.rows/10)); err != nil {
			return err
		}
	}
	active := b.rows * 9 / 10
	if err := b.require("SELECT count(*) FROM ad WHERE status='active';", fmt.Sprint(active)); err != nil {
		return err
	}
	if err := b.save("counts", fmt.Sprintf("moderation|sellers|min|max\n%s\nactive=%d\nremaining=%d", counts, active, b.rows-active)); err != nil {
		return err
	}
	if _, err := b.sql("ads", "VACUUM ANALYZE;"); err != nil {
		return err
	}
	pages, err := b.sql("ads", `SELECT json_agg(json_build_object('all',ids,'moderation',pending) ORDER BY user_id)
 FROM (SELECT user_id,(array_agg(id ORDER BY updated_at DESC,id DESC))[1:20] ids,
 (array_agg(id ORDER BY updated_at DESC,id DESC) FILTER (WHERE status='moderation'))[1:20] pending
 FROM ad GROUP BY user_id) pages;`)
	if err != nil {
		return err
	}
	path := filepath.Join(b.work, "pages.json")
	b.env = append(b.env, "PAGES="+path)
	return os.WriteFile(path, []byte(pages), 0600)
}

func (b *bench) mine(smoke bool, load func(string, int, string) error) error {
	if err := b.seedMine(); err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(b.dir, "..", "migrations", "ads", "10_optimization.sql"))
	if err != nil {
		return err
	}
	up, down, ok := strings.Cut(string(data), "-- +goose Down")
	if !ok {
		return fmt.Errorf("missing migration 10 rollback")
	}
	warm, duration := "4s", "10s"
	if smoke {
		warm, duration = "1s", "1s"
	}
	for _, stage := range []string{"mine_before", "mine_10", "mine_status", "mine_rollback"} {
		switch stage {
		case "mine_10":
			_, err = b.sql("ads", up)
		case "mine_status":
			_, err = b.script("ads", "mine_status")
		case "mine_rollback":
			_, err = b.sql("ads", "DROP INDEX bench_user_status_updated;\n"+down)
		}
		if err != nil {
			return err
		}
		plan, err := b.script("ads", "mine_plan")
		if err != nil {
			return err
		}
		if err := b.save(stage, plan); err != nil {
			return err
		}
		if _, err := b.sql("ads", "SELECT pg_stat_reset();"); err != nil {
			return err
		}
		if err := load(stage+"_warm", 8, warm); err != nil {
			return err
		}
		for _, vus := range []int{1, 8, 32} {
			if err := load(stage, vus, duration); err != nil {
				return err
			}
		}
		if err := load(stage+"_moderation", 8, duration); err != nil {
			return err
		}
		time.Sleep(1200 * time.Millisecond)
		stats, err := b.sql("ads", `SELECT indexrelname,idx_scan,idx_tup_read
 FROM pg_stat_user_indexes WHERE relname IN ('ad','ad_image') ORDER BY 1;`)
		if err != nil {
			return err
		}
		if err := b.save(stage+"-stats", "index|scans|tuples_read\n"+stats); err != nil {
			return err
		}
	}
	return nil
}
