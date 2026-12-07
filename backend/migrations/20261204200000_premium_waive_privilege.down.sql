DELETE FROM role_privilege WHERE created_by = 'rbac-waive';
DELETE FROM privilege
WHERE created_by = 'rbac-waive'
  AND NOT EXISTS (SELECT 1 FROM role_privilege WHERE role_privilege.privilege_id = privilege.id);
