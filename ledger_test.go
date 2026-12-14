package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestValidation(t *testing.T) {
	for _, v := range []Transfer{{1, 100}, {2, 0}, {2, -1}, {0, 33}} {
		if _, err := (Ledger{}).Post(t.Context(), 1, "", v); !errors.Is(err, ErrInvalid) {
			t.Fatal(v)
		}
	}
	h := api(Ledger{}, "one", "two")
	for _, c := range []struct {
		token, body string
		code        int
	}{{"wrong", "{}", 401}, {"one", `{"from":2,"to":1,"amount":50}`, 400}, {"two", `{"to":1,"amount":1.2}`, 400}} {
		req := httptest.NewRequest("POST", "/transfers", strings.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Idempotency-Key", key(1))
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != c.code {
			t.Fatal(res.Code)
		}
	}
}
func key(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

func fixture(t testing.TB) Ledger {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to a disposable PostgreSQL database")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test database URL")
	}
	name := fmt.Sprintf("test_%d", time.Now().UnixNano())
	cfg.ConnConfig.RuntimeParams["search_path"] = name
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("pool setup failed")
	}
	if _, err = p.Exec(ctx, "CREATE SCHEMA "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer p.Close()
		if _, err := p.Exec(context.Background(), "DROP SCHEMA "+name+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	for _, path := range []string{"migrations/001_ledger.sql", "examples/seed.sql"} {
		sql, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = p.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	return Ledger{p}
}
func check(t testing.TB, l Ledger, want, count int64) {
	t.Helper()
	var one, total, n int64
	if err := l.pool.QueryRow(t.Context(), "SELECT (SELECT balance FROM accounts WHERE id=1),sum(balance)::bigint,(SELECT count(*) FROM transfers) FROM accounts").Scan(&one, &total, &n); err != nil {
		t.Fatal(err)
	}
	if one != want || total != 200000 || n != count {
		t.Fatalf("first %d, total %d, transfers %d", one, total, n)
	}
}

func TestConcurrent(t *testing.T) {
	l := fixture(t)
	var wg sync.WaitGroup
	var commits atomic.Int64
	for i := range 64 {
		wg.Go(func() {
			from := int64(1 + i%2)
			replay, err := l.Post(t.Context(), from, key(i%16), Transfer{3 - from, 50})
			if err != nil {
				t.Error(err)
			} else if !replay {
				commits.Add(1)
			}
		})
	}
	wg.Wait()
	if commits.Load() != 16 {
		t.Fatal(commits.Load())
	}
	check(t, l, 100000, 16)
	if _, err := l.Post(t.Context(), 1, key(0), Transfer{2, 30}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
}
func TestOverdraft(t *testing.T) {
	l := fixture(t)
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			_, err := l.Post(t.Context(), 1, key(i), Transfer{2, 30000})
			if err != nil && !errors.Is(err, ErrFunds) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	check(t, l, 10000, 3)
}
func TestAPI(t *testing.T) {
	l := fixture(t)
	h := api(l, "one", "two")
	for _, status := range []int{201, 200} {
		req := httptest.NewRequest("POST", "/transfers", strings.NewReader(`{"to":2,"amount":500}`))
		req.Header.Set("Authorization", "Bearer one")
		req.Header.Set("Idempotency-Key", key(42))
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatal(res.Code)
		}
	}
	check(t, l, 99500, 1)
	req := httptest.NewRequest("GET", "/balance", nil)
	req.Header.Set("Authorization", "Bearer two")
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != 200 || !strings.Contains(res.Body.String(), "100500") {
		t.Fatal(res.Body)
	}
}
func BenchmarkTransfers(b *testing.B) {
	l := fixture(b)
	var id atomic.Int64
	b.ResetTimer()
	b.RunParallel(func(p *testing.PB) {
		for p.Next() {
			i := id.Add(1)
			from := 1 + i%2
			if replay, err := l.Post(b.Context(), from, key(int(i)), Transfer{3 - from, 1}); err != nil || replay {
				b.Error(err)
				return
			}
		}
	})
	b.StopTimer()
	check(b, l, 100000+int64(b.N%2), int64(b.N))
}
