-- Routes stop checking privileges when the code is rolled back; this removes only what up added.
DELETE FROM role_privilege WHERE created_by = 'migration:enforce-privileges'
   OR privilege_id IN (SELECT id FROM privilege WHERE created_by = 'migration:enforce-privileges');
DELETE FROM privilege WHERE created_by = 'migration:enforce-privileges';
