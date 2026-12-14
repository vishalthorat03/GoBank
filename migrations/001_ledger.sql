BEGIN;
CREATE TABLE accounts (
 id bigint PRIMARY KEY,
 balance bigint NOT NULL CHECK (balance >= 0)
);
CREATE TABLE transfers (
 sender bigint NOT NULL REFERENCES accounts,
 request_id uuid NOT NULL,
 recipient bigint NOT NULL REFERENCES accounts,
 amount bigint NOT NULL CHECK (amount > 0),
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(sender, request_id),
 CHECK (sender <> recipient)
);
COMMIT;
