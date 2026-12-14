# Walking through one transfer

## Locking and conservation

Two concurrent senders can both read the same initial balance before either commits. GoBank takes PostgreSQL row locks for both accounts in ascending ID order. A reverse transfer locks the same pair in the same order. After checking available funds, a single UPDATE subtracts and adds the same integer. A database check rejects negatives. Any error rolls back both the history insert and the balance changes.

```mermaid
sequenceDiagram
  participant API
  participant DB
  API->>DB: BEGIN and lock both rows by ID
  API->>DB: Insert sender and request ID with terms
  alt key exists
    API->>DB: Compare stored terms
    DB-->>API: Replay or conflict
  else insufficient balance
    API->>DB: Roll back
  else sufficient balance
    API->>DB: Debit and credit, then commit
  end
```

**Why lock both rows instead of the sender?** Updating the recipient also acquires a lock. Opposite transfers could each hold one row while waiting for the other. Ordered locking removes that cycle within this code path. Other writers must follow the same convention. Serializable transactions with retries are an alternative. Hot accounts still serialize work.

**Reproduce** — TestOverdraft submits sixteen withdrawals of 30000 from 100000. Predict the number of commits, the final balances and the number of history rows before running it.

## Retry safety

A client may lose the success response after commit. The primary key on (sender, request_id) makes duplicate detection durable across processes. INSERT ON CONFLICT DO NOTHING allows the transaction to continue and compare the original amount and recipient. A retry is recognized before checking the current balance. A process-local cache could lose this knowledge after restart.

**Why can a replay succeed with insufficient funds today?** It reports the earlier commit and does not debit again. A new key represents a new request. Reusing the same key with changed terms returns a conflict for valid accounts.

**Reproduce** — TestConcurrent uses 64 goroutines and 16 distinct requests, half in each direction. Inspect how it verifies the commit count, total balance, per-account amount and conflict response. TestAPI checks 201 followed by 200 and reads the recipient balance.

## Identity and limits

The caller supplies a recipient and amount. Token selection fixes the sender. Strict JSON decoding rejects a supplied sender, fractional values and extra fields. The timeout bounds time spent waiting for database locks. The API deliberately returns a generic 503 on an uncertain commit so clients can retry safely without receiving database details.

**How would you support more users?** Replace the two demo tokens with a verified identity and a database-backed account permission check. Store an audit trail of authorization decisions. Avoid logging authorization headers.

**Reproduce** — TestValidation exercises invalid amounts and forged sender fields without opening a database. Compare its coverage with the full Compose run. The benchmark measures ledger calls over the database network, excluding the HTTP and authentication layers.
