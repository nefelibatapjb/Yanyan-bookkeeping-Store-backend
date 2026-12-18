-- name: ListBudgetsWithSpent :many
SELECT 
    b.id, 
    b.category_id, 
    b.amount AS budget_amount, 
    b.period, 
    b.start_date, 
    b.end_date,
    c.name AS category_name,
    COALESCE((
        SELECT SUM(t.amount + t.fee_amount)
        FROM transactions t
        WHERE t.ledger_id = b.ledger_id -- 替换点 1
          AND t.category_id = b.category_id
          AND t.type = 'expense'
          AND t.deleted_at IS NULL
          -- 关键：让流水的时间落在该条预算自身的周期内
          AND t.transacted_at >= b.start_date
          AND t.transacted_at <= COALESCE(b.end_date, '9999-12-31'::date)
          AND t.category_id NOT IN (SELECT id FROM categories WHERE name = '余额调整' AND ledger_id = t.ledger_id) -- 替换点 2
    ), 0)::BIGINT AS spent_amount
FROM budgets b
LEFT JOIN categories c ON b.category_id = c.id
WHERE b.ledger_id = $1 -- 替换点 3
  AND b.start_date <= sqlc.arg(end_date)
  AND (b.end_date IS NULL OR b.end_date >= sqlc.arg(start_date))
ORDER BY b.created_at DESC;

-- name: CreateBudget :one
INSERT INTO budgets (user_id, ledger_id, category_id, amount, period, start_date, end_date)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdateBudget :exec
UPDATE budgets
SET category_id = $3, amount = $4, period = $5, start_date = $6, end_date = $7, updated_at = now()
WHERE id = $1 AND ledger_id = $2;

-- name: DeleteBudget :exec
DELETE FROM budgets WHERE id = $1 AND ledger_id = $2;

-- name: CheckOverlappingBudget :one
SELECT id FROM budgets
WHERE ledger_id = $1 
  AND category_id = $2
  AND start_date <= sqlc.arg(end_date)
  AND (end_date IS NULL OR end_date >= sqlc.arg(start_date))
LIMIT 1;