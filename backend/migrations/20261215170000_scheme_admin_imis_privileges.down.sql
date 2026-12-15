-- Remove only the grants the up migration added.
DELETE FROM role_privilege WHERE created_by = 'migration:scheme-admin-imis-privileges';
