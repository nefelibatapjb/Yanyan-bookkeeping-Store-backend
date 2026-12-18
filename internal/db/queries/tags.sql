-- name: ListTags :many
SELECT id, user_id, ledger_id, name, color, created_at
FROM tags
WHERE ledger_id = $1 AND deleted_at IS NULL
ORDER BY name ASC;

-- name: CreateTag :one
INSERT INTO tags (user_id, ledger_id, name, color)
VALUES ($1, $2, $3, $4)
RETURNING id, name, color, created_at;

-- name: SoftDeleteTag :exec
UPDATE tags SET deleted_at = now()
WHERE id = $1 AND ledger_id = $2 AND deleted_at IS NULL;

-- name: AddTransactionTag :exec
INSERT INTO transaction_tags (transaction_id, tag_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: RemoveTransactionTag :exec
DELETE FROM transaction_tags
WHERE transaction_id = $1 AND tag_id = $2;

-- name: ListTagsByTransaction :many
SELECT t.id, t.name, t.color
FROM tags t
JOIN transaction_tags tt ON tt.tag_id = t.id
WHERE tt.transaction_id = $1 AND t.deleted_at IS NULL
ORDER BY t.name ASC;