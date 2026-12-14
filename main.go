package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"syscall"
	"time"
)

var uuid = regexp.MustCompile("^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$")

func api(l Ledger, a, b string) http.Handler {
	keys := [2][32]byte{sha256.Sum256([]byte("Bearer " + a)), sha256.Sum256([]byte("Bearer " + b))}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		token := sha256.Sum256([]byte(r.Header.Get("Authorization")))
		var account int64
		for i, k := range keys {
			if subtle.ConstantTimeCompare(k[:], token[:]) == 1 {
				account = int64(i + 1)
			}
		}
		if account == 0 {
			http.Error(w, "unauthorized", 401)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /balance":
			var balance int64
			if err := l.pool.QueryRow(ctx, "SELECT balance FROM accounts WHERE id=$1", account).Scan(&balance); err != nil {
				http.Error(w, "unavailable", 503)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]int64{"id": account, "balance": balance})
		case "POST /transfers":
			key := r.Header.Get("Idempotency-Key")
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
			d.DisallowUnknownFields()
			var t Transfer
			if !uuid.MatchString(key) || d.Decode(&t) != nil || d.Decode(new(any)) != io.EOF {
				http.Error(w, "invalid request", 400)
				return
			}
			replay, err := l.Post(ctx, account, key, t)
			switch {
			case errors.Is(err, ErrInvalid):
				http.Error(w, err.Error(), 400)
			case errors.Is(err, ErrConflict), errors.Is(err, ErrFunds):
				http.Error(w, err.Error(), 409)
			case err != nil:
				http.Error(w, "retry with the same key", 503)
			default:
				w.Header().Set("Content-Type", "application/json")
				if !replay {
					w.WriteHeader(201)
				}
				_ = json.NewEncoder(w).Encode(map[string]bool{"replayed": replay})
			}
		default:
			http.NotFound(w, r)
		}
	})
}
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	a, b, dsn := os.Getenv("TOKEN_ONE"), os.Getenv("TOKEN_TWO"), os.Getenv("DATABASE_URL")
	if len(a) < 32 || len(b) < 32 || a == b || dsn == "" {
		return errors.New("provide distinct 32+ byte tokens and DATABASE_URL")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()
	check, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if pool.Ping(check) != nil {
		return errors.New("database unavailable")
	}
	addr := os.Getenv("LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8090"
	}
	s := &http.Server{Addr: addr, Handler: api(Ledger{pool}, a, b), ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	done := make(chan error, 1)
	go func() { done <- s.ListenAndServe() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		drain, finish := context.WithTimeout(context.Background(), 6*time.Second)
		defer finish()
		return s.Shutdown(drain)
	}
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
