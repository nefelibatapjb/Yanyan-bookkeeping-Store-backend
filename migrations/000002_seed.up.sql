-- ============================================================
-- 1. 基础角色 (Roles)
-- ============================================================
INSERT INTO roles (code, name, description) VALUES
('user', '普通用户', '默认注册用户'),
('admin', '管理员', '系统管理员');

-- ============================================================
-- 2. 基础权限 (Permissions)
-- ============================================================
INSERT INTO permissions (code, description) VALUES
('transaction:create', '创建交易流水'),
('transaction:read', '查看交易流水'),
('transaction:update', '修改交易流水'),
('transaction:delete', '删除交易流水'),
('account:manage', '管理账户'),
('category:manage', '管理分类'),
('tag:manage', '管理标签'),
('budget:manage', '管理预算'),
('recurring:manage', '管理周期规则'),
('stats:view', '查看统计报表'),
('org:manage', '管理组织(预留)');

-- ============================================================
-- 3. 角色-权限关联 (Role Permissions)
-- 普通用户拥有除 org:manage 外的所有权限
-- ============================================================
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r, permissions p
WHERE r.code = 'user' AND p.code <> 'org:manage';