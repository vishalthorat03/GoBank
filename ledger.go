package main

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Transfer struct {
	To     int64 `json:"to"`
	Amount int64 `json:"amount"`
}

var (
	ErrFunds    = errors.New("insufficient balance")
	ErrConflict = errors.New("request ID reused with different terms")
	ErrInvalid  = errors.New("invalid transfer")
)

type Ledger struct{ pool *pgxpool.Pool }

// Post returns true on a replay. The caller supplies the authenticated sender.
func (l Ledger) Post(ctx context.Context, from int64, key string, t Transfer) (bool, error) {
	if t.Amount <= 0 || t.To <= 0 || from <= 0 || from == t.To {
		return false, ErrInvalid
	}
	replay := false
	err := pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		// Lock in primary-key order even when two customers pay each other.
		rows, err := tx.Query(ctx, "SELECT id,balance FROM accounts WHERE id IN ($1,$2) ORDER BY id FOR UPDATE", from, t.To)
		if err != nil {
			return err
		}
		type account struct{ ID, Balance int64 }
		accounts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[account])
		if err != nil {
			return err
		}
		if len(accounts) != 2 {
			return ErrInvalid
		}
		tag, err := tx.Exec(ctx, "INSERT INTO transfers(sender,request_id,recipient,amount) VALUES($1,$2::text::uuid,$3,$4) ON CONFLICT DO NOTHING", from, key, t.To, t.Amount)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var original Transfer
			err = tx.QueryRow(ctx, "SELECT recipient,amount FROM transfers WHERE sender=$1 AND request_id=$2::text::uuid", from, key).Scan(&original.To, &original.Amount)
			if err != nil {
				return err
			}
			if original != t {
				return ErrConflict
			}
			replay = true
			return nil
		}
		for _, a := range accounts {
			if a.ID == from && a.Balance < t.Amount {
				return ErrFunds
			}
		}
		_, err = tx.Exec(ctx, "UPDATE accounts SET balance=balance+CASE WHEN id=$1 THEN -$3::bigint ELSE $3::bigint END WHERE id IN ($1,$2)", from, t.To, t.Amount)
		return err
	})
	return replay, err
}
