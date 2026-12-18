-- name: ListRecurringRules :many
SELECT id, user_id, ledger_id, account_id, category_id, amount, note, frequency,
       next_trigger_at, active, created_at, updated_at
FROM recurring_rules
WHERE ledger_id = $1
ORDER BY next_trigger_at ASC;

-- name: CreateRecurringRule :one
INSERT INTO recurring_rules (user_id, ledger_id, account_id, category_id, amount, note, frequency, next_trigger_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, amount, frequency, next_trigger_at, created_at;

-- name: UpdateRecurringRule :exec
UPDATE recurring_rules
SET account_id = $3, category_id = $4, amount = $5, note = $6,
    frequency = $7, next_trigger_at = $8, active = $9, updated_at = now()
WHERE id = $1 AND ledger_id = $2;

-- name: DeleteRecurringRule :exec
DELETE FROM recurring_rules WHERE id = $1 AND ledger_id = $2;

-- name: ListDueRecurringRules :many
SELECT id, user_id, ledger_id, account_id, category_id, amount, note, frequency, next_trigger_at
FROM recurring_rules
WHERE active = true AND next_trigger_at <= $1
ORDER BY next_trigger_at ASC;

-- name: CreatePendingTransaction :one
INSERT INTO pending_transactions (user_id, ledger_id, rule_id, amount, note, expected_date)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, rule_id, amount, expected_date, status, created_at;

-- name: ListPendingTransactions :many
SELECT pt.id, pt.rule_id, pt.amount, pt.note, pt.expected_date, pt.status,
       rr.frequency, rr.category_id, rr.account_id, c.name AS category_name, a.name AS account_name
FROM pending_transactions pt
JOIN recurring_rules rr ON rr.id = pt.rule_id
JOIN categories c ON c.id = rr.category_id
JOIN accounts a ON a.id = rr.account_id
WHERE pt.ledger_id = $1 AND pt.status = 'pending'
ORDER BY pt.expected_date ASC;

-- name: UpdatePendingStatus :exec
UPDATE pending_transactions SET status = $3, updated_at = now()
WHERE id = $1 AND ledger_id = $2 AND status = 'pending';

-- name: UpdateRecurringNextTrigger :exec
UPDATE recurring_rules SET next_trigger_at = $2, updated_at = now()
WHERE id = $1;

-- name: DeletePendingByRuleID :exec
DELETE FROM pending_transactions WHERE rule_id = $1;