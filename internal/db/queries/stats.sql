-- name: GetMonthlyStats :one
SELECT
    COALESCE(SUM(CASE WHEN t.type = 'income' THEN t.amount ELSE 0 END), 0)::BIGINT AS total_income,
    COALESCE(SUM(CASE WHEN t.type = 'expense' THEN t.amount + t.fee_amount ELSE 0 END), 0)::BIGINT AS total_expense
FROM transactions t
LEFT JOIN categories c ON t.category_id = c.id
WHERE t.user_id = sqlc.arg(user_id)
  AND t.deleted_at IS NULL
  AND t.transacted_at >= sqlc.arg(from_date)
  AND t.transacted_at <= sqlc.arg(to_date)
  AND (c.name IS NULL OR c.name != '余额调整') -- 排除余额调整
  AND (sqlc.narg(account_id)::bigint IS NULL OR t.account_id = sqlc.narg(account_id) OR t.from_account_id = sqlc.narg(account_id));

-- name: GetCategoryExpenseStats :many
SELECT c.id, c.name, SUM(t.amount + t.fee_amount)::BIGINT AS total
FROM transactions t
JOIN categories c ON c.id = t.category_id
WHERE t.user_id = sqlc.arg(user_id)
  AND t.type = 'expense'
  AND t.deleted_at IS NULL
  AND t.transacted_at >= sqlc.arg(from_date)
  AND t.transacted_at <= sqlc.arg(to_date)
  AND c.name != '余额调整' -- 排除余额调整
  AND (sqlc.narg(account_id)::bigint IS NULL OR t.account_id = sqlc.narg(account_id))
GROUP BY c.id, c.name
ORDER BY total DESC;

-- name: GetTrendStats :many
SELECT
    to_char(t.transacted_at, 'YYYY-MM') AS month,
    COALESCE(SUM(CASE WHEN t.type = 'income' THEN t.amount ELSE 0 END), 0)::BIGINT AS income,
    COALESCE(SUM(CASE WHEN t.type = 'expense' THEN t.amount + t.fee_amount ELSE 0 END), 0)::BIGINT AS expense
FROM transactions t
WHERE t.user_id = sqlc.arg(user_id)
  AND t.deleted_at IS NULL
  AND t.transacted_at >= sqlc.arg(from_date)
  -- 修复点：明确使用 t.user_id
  AND t.category_id NOT IN (SELECT id FROM categories WHERE name = '余额调整' AND user_id = t.user_id)
GROUP BY to_char(t.transacted_at, 'YYYY-MM')
ORDER BY month ASC;

-- name: GetAccountTrendStats :many
SELECT
    to_char(t.transacted_at, 'YYYY-MM') AS month,
    COALESCE(SUM(CASE WHEN t.type = 'income' THEN t.amount ELSE 0 END), 0)::BIGINT AS income,
    COALESCE(SUM(CASE WHEN t.type = 'expense' THEN t.amount + t.fee_amount ELSE 0 END), 0)::BIGINT AS expense
FROM transactions t
WHERE t.user_id = sqlc.arg(user_id)
  AND t.deleted_at IS NULL
  AND t.transacted_at >= sqlc.arg(from_date)
  -- 修复点：明确使用 t.user_id
  AND t.category_id NOT IN (SELECT id FROM categories WHERE name = '余额调整' AND user_id = t.user_id)
  AND (
    sqlc.narg(account_id)::bigint IS NULL 
    OR t.account_id = sqlc.narg(account_id) 
    OR t.from_account_id = sqlc.narg(account_id)
  )
GROUP BY to_char(t.transacted_at, 'YYYY-MM')
ORDER BY month ASC;