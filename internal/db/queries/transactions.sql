-- name: ListTransactions :many
SELECT 
    t.id, t.user_id, t.ledger_id, t.type, t.account_id, t.from_account_id, t.to_account_id,
    t.category_id, t.amount, t.fee_amount, t.note, t.transacted_at, t.reconciled_at,
    t.reversal_of_id, t.created_at,
    a.name AS account_name,
    fa.name AS from_account_name,
    ta.name AS to_account_name,
    c.name AS category_name
FROM transactions t
LEFT JOIN accounts a ON t.account_id = a.id
LEFT JOIN accounts fa ON t.from_account_id = fa.id
LEFT JOIN accounts ta ON t.to_account_id = ta.id
LEFT JOIN categories c ON t.category_id = c.id
WHERE t.ledger_id = sqlc.arg(ledger_id)
  AND t.deleted_at IS NULL
  AND t.transacted_at >= sqlc.arg(from_date)
  AND t.transacted_at <= sqlc.arg(to_date)
  AND (sqlc.narg(account_id)::bigint IS NULL OR t.account_id = sqlc.narg(account_id) OR t.from_account_id = sqlc.narg(account_id) OR t.to_account_id = sqlc.narg(account_id))
  AND (sqlc.narg(tag_id)::bigint IS NULL OR t.id IN (
      SELECT transaction_id FROM transaction_tags WHERE tag_id = sqlc.narg(tag_id)
  ))
ORDER BY t.transacted_at DESC, t.id DESC
LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(page_offset);

-- name: GetTransaction :one
SELECT id, user_id, ledger_id, type, account_id, from_account_id, to_account_id,
       category_id, amount, fee_amount, note, transacted_at, reconciled_at,
       reversal_of_id, created_at
FROM transactions
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: CreateTransaction :one
INSERT INTO transactions (
    user_id, ledger_id, type, account_id, from_account_id, to_account_id,
    category_id, amount, fee_amount, note, transacted_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: CreateReversalTransaction :one
INSERT INTO transactions (
    user_id, ledger_id, type, account_id, from_account_id, to_account_id,
    category_id, amount, fee_amount, note, transacted_at, reversal_of_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING id, type, amount, transacted_at, created_at;

-- name: UpdateTransaction :exec
UPDATE transactions
SET category_id = $3, note = $4, transacted_at = $5, updated_at = now()
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: SoftDeleteTransaction :exec
UPDATE transactions SET deleted_at = now(), updated_at = now()
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: ReconcileTransaction :exec
UPDATE transactions SET reconciled_at = now(), updated_at = now()
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: ListTrashTransactions :many
SELECT id, type, amount, note, transacted_at, deleted_at
FROM transactions
WHERE ledger_id = $1 AND deleted_at IS NOT NULL
ORDER BY deleted_at DESC
LIMIT $2 OFFSET $3;

-- name: RestoreTransaction :exec
UPDATE transactions SET deleted_at = NULL, updated_at = now()
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NOT NULL;

-- name: CountTransactions :one
SELECT COUNT(*) FROM transactions t
WHERE t.ledger_id = sqlc.arg(ledger_id)
  AND t.deleted_at IS NULL
  AND t.transacted_at >= sqlc.arg(from_date)
  AND t.transacted_at <= sqlc.arg(to_date)
  AND (sqlc.narg(account_id)::bigint IS NULL OR t.account_id = sqlc.narg(account_id) OR t.from_account_id = sqlc.narg(account_id) OR t.to_account_id = sqlc.narg(account_id))
  AND (sqlc.narg(tag_id)::bigint IS NULL OR t.id IN (
      SELECT transaction_id FROM transaction_tags WHERE tag_id = sqlc.narg(tag_id)
  ));

-- name: GetTransactionForUpdate :one
SELECT id, user_id, ledger_id, type, account_id, from_account_id, to_account_id, amount, fee_amount
FROM transactions
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: ExportTransactions :many
SELECT 
    t.id, t.type, t.amount, t.fee_amount, t.note, t.transacted_at,
    a.name AS account_name, c.name AS category_name
FROM transactions t
LEFT JOIN accounts a ON t.account_id = a.id
LEFT JOIN categories c ON t.category_id = c.id
WHERE t.ledger_id = $1
  AND t.deleted_at IS NULL
  AND t.transacted_at >= sqlc.arg(from_date)
  AND t.transacted_at <= sqlc.arg(to_date)
ORDER BY t.transacted_at DESC, t.id DESC;

-- name: UpdateTransactionFull :exec
UPDATE transactions
SET 
    amount = $3, 
    category_id = $4, 
    note = $5, 
    transacted_at = $6, 
    updated_at = now()
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: UpdateTransactionBase :exec
UPDATE transactions
SET amount = $3, category_id = $4, note = $5, transacted_at = $6, updated_at = now()
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: DeleteTransactionTags :exec
DELETE FROM transaction_tags WHERE transaction_id = $1;