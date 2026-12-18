-- ============================================================
-- 1. 给所有业务表增加 ledger_id 字段（暂时允许为空）
-- ============================================================
ALTER TABLE accounts ADD COLUMN IF NOT EXISTS ledger_id BIGINT REFERENCES ledgers(id);
ALTER TABLE categories ADD COLUMN IF NOT EXISTS ledger_id BIGINT REFERENCES ledgers(id);
ALTER TABLE transactions ADD COLUMN IF NOT EXISTS ledger_id BIGINT REFERENCES ledgers(id);
ALTER TABLE tags ADD COLUMN IF NOT EXISTS ledger_id BIGINT REFERENCES ledgers(id);
ALTER TABLE budgets ADD COLUMN IF NOT EXISTS ledger_id BIGINT REFERENCES ledgers(id);
ALTER TABLE recurring_rules ADD COLUMN IF NOT EXISTS ledger_id BIGINT REFERENCES ledgers(id);
ALTER TABLE pending_transactions ADD COLUMN IF NOT EXISTS ledger_id BIGINT REFERENCES ledgers(id);

-- ============================================================
-- 2. 为现有每个用户创建“默认个人账本”，并建立成员关系
-- 注意：如果已经创建过同名账本，跳过重复创建
-- ============================================================
INSERT INTO ledgers (name, type)
SELECT u.nickname || '的个人账本', 'personal'
FROM users u
WHERE NOT EXISTS (
    SELECT 1 FROM ledgers l WHERE l.name = u.nickname || '的个人账本'
);

INSERT INTO ledger_members (ledger_id, user_id, role)
SELECT l.id, u.id, 'owner'
FROM ledgers l
JOIN users u ON l.name = u.nickname || '的个人账本'
ON CONFLICT (ledger_id, user_id) DO NOTHING;

-- ============================================================
-- 3. 把旧业务数据的 ledger_id 洗入
-- ============================================================
UPDATE accounts a SET ledger_id = lm.ledger_id FROM ledger_members lm WHERE a.user_id = lm.user_id AND a.ledger_id IS NULL;
UPDATE categories c SET ledger_id = lm.ledger_id FROM ledger_members lm WHERE c.user_id = lm.user_id AND c.ledger_id IS NULL;
UPDATE transactions t SET ledger_id = lm.ledger_id FROM ledger_members lm WHERE t.user_id = lm.user_id AND t.ledger_id IS NULL;
UPDATE tags t SET ledger_id = lm.ledger_id FROM ledger_members lm WHERE t.user_id = lm.user_id AND t.ledger_id IS NULL;
UPDATE budgets b SET ledger_id = lm.ledger_id FROM ledger_members lm WHERE b.user_id = lm.user_id AND b.ledger_id IS NULL;
UPDATE recurring_rules r SET ledger_id = lm.ledger_id FROM ledger_members lm WHERE r.user_id = lm.user_id AND r.ledger_id IS NULL;
UPDATE pending_transactions p SET ledger_id = lm.ledger_id FROM ledger_members lm WHERE p.user_id = lm.user_id AND p.ledger_id IS NULL;

-- ============================================================
-- 4. 兜底清理孤儿数据：必须先删子表，再删父表
-- ============================================================
DELETE FROM pending_transactions WHERE ledger_id IS NULL;
DELETE FROM transactions WHERE ledger_id IS NULL;
DELETE FROM recurring_rules WHERE ledger_id IS NULL;
DELETE FROM budgets WHERE ledger_id IS NULL;
DELETE FROM tags WHERE ledger_id IS NULL;
DELETE FROM categories WHERE ledger_id IS NULL;
DELETE FROM accounts WHERE ledger_id IS NULL;

-- ============================================================
-- 5. 将 ledger_id 设为非空
-- ============================================================
ALTER TABLE accounts ALTER COLUMN ledger_id SET NOT NULL;
ALTER TABLE categories ALTER COLUMN ledger_id SET NOT NULL;
ALTER TABLE transactions ALTER COLUMN ledger_id SET NOT NULL;
ALTER TABLE tags ALTER COLUMN ledger_id SET NOT NULL;
ALTER TABLE budgets ALTER COLUMN ledger_id SET NOT NULL;
ALTER TABLE recurring_rules ALTER COLUMN ledger_id SET NOT NULL;
ALTER TABLE pending_transactions ALTER COLUMN ledger_id SET NOT NULL;