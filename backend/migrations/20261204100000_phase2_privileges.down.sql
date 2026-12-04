DELETE FROM role_privilege WHERE created_by = 'rbac-phase2';
DELETE FROM privilege
WHERE created_by = 'rbac-phase2'
  AND NOT EXISTS (SELECT 1 FROM role_privilege WHERE role_privilege.privilege_id = privilege.id);
