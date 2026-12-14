# GoBank · Personal project

## Résumé

- Built a Go and PostgreSQL transfer simulator using ordered row locks, atomic balance updates and sender-scoped idempotency keys to handle concurrent retries.
- Verified balance conservation and overdraft prevention in race-enabled integration tests. Exercised 64 concurrent requests for 16 distinct transfers on disposable Docker Compose infrastructure.

## LinkedIn draft

Imagine clicking “transfer” again because the first response never arrived. How should an API tell whether the money already moved?

I built GoBank as a two-account simulator to explore that question. A transfer has an ID scoped to the sender. PostgreSQL stores its terms and both balance updates in one transaction. A repeated request returns the original success without debiting again. Changing the amount under the same key returns a conflict.

One ordering detail matters. I check for a replay before checking available funds. An earlier successful payment might have emptied the account, and the retry should still report success.

I tested 64 concurrent calls for 16 unique transfers and verified exactly 16 history rows and an unchanged total. In another test just three of sixteen competing withdrawals of 30000 could commit against a balance of 100000. The next question I want to investigate is how long a transfer waits behind a busy account.

#Golang #PostgreSQL #BackendEngineering

## Demo and interview

Run `./verify.ps1` with the images cached. Show the two replay flags and final sender balance. Open ledger.go and trace the ordered SELECT, history insert, conflict check and combined update. Finish with the conservation checks in TestConcurrent and TestOverdraft. Use synthetic data and keep credentials off screen.

**Can the Go race detector find a lost update in PostgreSQL?** No. It detects unsynchronized Go memory access. Database correctness requires concurrency tests and explicit invariants.

**Why use integer balances?** The example has a fixed unit and avoids binary floating-point rounding. A multi-currency ledger would need explicit scales and conversion rules.

**What if a caller cancels during commit?** The outcome may be uncertain. Retry the same key and terms to recover the committed result or perform the missing transfer once. See DESIGN.md for further questions.

## Search terms

Golang, PostgreSQL, pgx, REST API, SQL transactions, row-level locking, concurrency, idempotency, Docker Compose, integration testing, race detector, pprof.
