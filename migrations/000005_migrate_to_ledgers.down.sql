ALTER TABLE pending_transactions DROP COLUMN ledger_id;
ALTER TABLE recurring_rules DROP COLUMN ledger_id;
ALTER TABLE budgets DROP COLUMN ledger_id;
ALTER TABLE tags DROP COLUMN ledger_id;
ALTER TABLE transactions DROP COLUMN ledger_id;
ALTER TABLE categories DROP COLUMN ledger_id;
ALTER TABLE accounts DROP COLUMN ledger_id;

-- 清除刚生成的账本和成员数据（只删这些，不动用户数据）
DELETE FROM ledger_members;
DELETE FROM ledgers;