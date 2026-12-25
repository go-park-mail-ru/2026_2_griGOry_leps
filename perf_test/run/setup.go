package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (b *bench) sql(db, query string) (string, error) {
	cmd := b.command("psql", "-XqAt", "-v", "ON_ERROR_STOP=1", "-d", db)
	cmd.Stdin = strings.NewReader(query)
	data, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("psql %s: %w", db, err)
	}
	return strings.TrimSpace(string(data)), nil
}

func (b *bench) script(db, name string) (string, error) {
	data, err := os.ReadFile(filepath.Join(b.dir, name+".sql"))
	if err != nil {
		return "", err
	}
	result, err := b.sql(db, string(data))
	if err != nil {
		return "", fmt.Errorf("%s.sql: %w", name, err)
	}
	return result, nil
}

func (b *bench) seed() error {
	if _, err := b.sql("postgres", "CREATE DATABASE auth;\nCREATE DATABASE ads;"); err != nil {
		return err
	}
	if _, err := b.script("auth", "auth"); err != nil {
		return err
	}
	if _, err := b.script("ads", "init"); err != nil {
		return err
	}
	if _, err := b.sql("auth", `
 INSERT INTO user_account(first_name,email,phone_number,password_hash,city_id,email_verified)
 SELECT 'Алексей','seller'||i||'@example.test','+7999'||lpad(i::text,7,'0'),
        'disabled',1,true FROM generate_series(1,100) i;
 INSERT INTO session SELECT replace(gen_random_uuid()::text,'-',''),user_id,now()+interval '2 hours'
 FROM user_account;`); err != nil {
		return err
	}
	if _, err := b.sql("ads", fmt.Sprintf(`INSERT INTO ad_image(user_id,url)
 SELECT 1+(i-1)%%100, '/uploads/listings/'||i||'.jpg' FROM generate_series(1,%d) i;`, b.rows)); err != nil {
		return err
	}
	categories, err := b.sql("ads", `SELECT string_agg(category_id::text,',' ORDER BY ord)
 FROM unnest(ARRAY['sport-bikes','electronics-phones','electronics-laptops'])
 WITH ORDINALITY AS t(slug,ord) JOIN category USING(slug);`)
	if err != nil {
		return err
	}
	if strings.Count(categories, ",") != 2 {
		return fmt.Errorf("missing categories: %s", categories)
	}
	b.env = append(b.env, "CATEGORIES="+categories)
	return nil
}

func (b *bench) sessions(port string) error {
	ids, err := b.sql("auth", "SELECT id FROM session ORDER BY user_id;")
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 10 * time.Second}
	defer client.CloseIdleConnections()
	accounts := make([]map[string]string, 0, 100)
	for _, id := range strings.Fields(ids) {
		req, err := http.NewRequestWithContext(b.ctx, http.MethodGet, "http://"+host+":"+port+"/api/csrf", nil)
		if err != nil {
			return err
		}
		req.AddCookie(&http.Cookie{Name: "session_id", Value: id})
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		var body struct {
			Token string `json:"csrf_token"`
		}
		err = json.NewDecoder(res.Body).Decode(&body)
		res.Body.Close()
		if err != nil || res.StatusCode != http.StatusOK || body.Token == "" {
			return fmt.Errorf("invalid CSRF response (%s)", res.Status)
		}
		accounts = append(accounts, map[string]string{"session": id, "token": body.Token})
	}
	if len(accounts) != 100 {
		return fmt.Errorf("expected 100 sessions, got %d", len(accounts))
	}
	data, err := json.Marshal(accounts)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(b.work, "sessions.json"), data, 0600)
}
