-- name: ListCategories :many
SELECT id, user_id, ledger_id, parent_id, name, type, sort_order, created_at
FROM categories
WHERE ledger_id = $1 AND deleted_at IS NULL
ORDER BY type, sort_order ASC, name ASC;

-- name: ListCategoriesByType :many
SELECT id, user_id, ledger_id, parent_id, name, type, sort_order, created_at
FROM categories
WHERE ledger_id = $1 AND type = $2 AND deleted_at IS NULL
ORDER BY sort_order ASC, name ASC;

-- name: GetCategory :one
SELECT id, user_id, ledger_id, parent_id, name, type, sort_order, created_at
FROM categories
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: CreateCategory :one
INSERT INTO categories (user_id, ledger_id, parent_id, name, type, sort_order)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateCategory :exec
UPDATE categories
SET parent_id = $3, name = $4, type = $5, sort_order = $6
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: SoftDeleteCategory :exec
UPDATE categories SET deleted_at = now()
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: CountTransactionsByCategory :one
SELECT COUNT(*) FROM transactions
WHERE category_id = $1 AND deleted_at IS NULL;

-- name: GetCategoryByNameAndType :one
SELECT id FROM categories
WHERE ledger_id = $1 AND name = $2 AND type = $3 AND deleted_at IS NULL
LIMIT 1;