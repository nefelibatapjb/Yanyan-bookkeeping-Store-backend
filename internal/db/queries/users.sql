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
INSERT INTO categories (user_id, name, type, sort_order)
VALUES 
    ($1, '餐饮', 'expense', 10),
    ($1, '交通', 'expense', 20),
    ($1, '购物', 'expense', 30),
    ($1, '居住', 'expense', 40),
    ($1, '娱乐', 'expense', 50),
    ($1, '医疗', 'expense', 60),
    ($1, '工资', 'income', 10),
    ($1, '理财', 'income', 20),
    ($1, '其他收入', 'income', 30),
    ($1, '余额调整', 'expense', 999), -- 新增：余额调整，排最后
    ($1, '余额调整', 'income', 999);  -- 新增：收入型余额调整，排最后

-- name: CloneDefaultAccounts :exec
INSERT INTO accounts (user_id, name, type, balance)
VALUES 
    ($1, '现金', 'cash', 0),
    ($1, '支付宝', 'alipay', 0),
    ($1, '微信', 'wechat', 0);

-- name: UpdateUserAvatar :exec
UPDATE users SET avatar = $2, updated_at = now() WHERE id = $1;