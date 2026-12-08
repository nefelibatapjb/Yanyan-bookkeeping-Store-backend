-- 删除角色权限关联和权限
DELETE FROM role_permissions;
DELETE FROM permissions;

-- 删除角色
DELETE FROM roles;