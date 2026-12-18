-- name: GetUserByEmail :one
SELECT id, email, password_hash, nickname, status, email_verified_at, created_at, updated_at, avatar
FROM users
WHERE email = $1;

-- name: GetUserByID :one
SELECT id, email, password_hash, nickname, status, email_verified_at, created_at, updated_at, avatar
FROM users
WHERE id = $1;

-- name: CreateUser :one
INSERT INTO users (email, password_hash, nickname)
VALUES ($1, $2, $3)
RETURNING id, email, nickname, status, created_at;

-- name: UpdateUserPassword :exec
UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1;

-- name: UpdateUserNickname :exec
UPDATE users SET nickname = $2, updated_at = now() WHERE id = $1;

-- name: GetUserPermissions :many
SELECT DISTINCT p.code
FROM permissions p
JOIN role_permissions rp ON rp.permission_id = p.id
JOIN user_roles ur ON ur.role_id = rp.role_id
WHERE ur.user_id = $1;

-- name: PingDB :one
SELECT 1 AS ok;

-- name: AssignRoleToUser :exec
INSERT INTO user_roles (user_id, role_id)
SELECT $1, id FROM roles WHERE code = $2;

-- name: CloneDefaultCategories :exec
INSERT INTO categories (user_id, ledger_id, name, type, sort_order)
VALUES 
    ($1, $2, '餐饮', 'expense', 10),
    ($1, $2, '交通', 'expense', 20),
    ($1, $2, '购物', 'expense', 30),
    ($1, $2, '居住', 'expense', 40),
    ($1, $2, '娱乐', 'expense', 50),
    ($1, $2, '医疗', 'expense', 60),
    ($1, $2, '工资', 'income', 10),
    ($1, $2, '理财', 'income', 20),
    ($1, $2, '其他收入', 'income', 30),
    ($1, $2, '余额调整', 'expense', 999),
    ($1, $2, '余额调整', 'income', 999);

-- name: CloneDefaultAccounts :exec
INSERT INTO accounts (user_id, ledger_id, name, type, balance)
VALUES 
    ($1, $2, '现金', 'cash', 0),
    ($1, $2, '支付宝', 'alipay', 0),
    ($1, $2, '微信', 'wechat', 0);

-- name: UpdateUserAvatar :exec
UPDATE users SET avatar = $2, updated_at = now() WHERE id = $1;

-- name: CreateDefaultLedger :one
INSERT INTO ledgers (name, type) VALUES ($1, 'personal') RETURNING id;

-- name: AddLedgerMember :exec
INSERT INTO ledger_members (ledger_id, user_id, role) VALUES ($1, $2, $3);