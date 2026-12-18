-- name: ListAccounts :many
SELECT id, user_id, ledger_id, name, type, balance, currency, is_active, created_at, updated_at
FROM accounts
WHERE ledger_id = $1 AND deleted_at IS NULL
ORDER BY created_at ASC;

-- name: GetAccount :one
SELECT id, user_id, ledger_id, name, type, balance, currency, is_active, created_at, updated_at
FROM accounts
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: CreateAccount :one
INSERT INTO accounts (user_id, ledger_id, name, type, balance, currency)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateAccount :exec
UPDATE accounts
SET name = $3, type = $4, is_active = $5, updated_at = now()
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: UpdateAccountBalance :exec
UPDATE accounts SET balance = balance + $3, updated_at = now()
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: SoftDeleteAccount :exec
UPDATE accounts SET deleted_at = now(), updated_at = now()
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: CountTransactionsByAccount :one
SELECT COUNT(*) FROM transactions
WHERE (account_id = $1 OR from_account_id = $1 OR to_account_id = $1) 
  AND deleted_at IS NULL;