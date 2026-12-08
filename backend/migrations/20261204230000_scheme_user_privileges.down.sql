UPDATE role_privilege SET effective_end_date = CURRENT_TIMESTAMP
WHERE created_by = 'migration' AND effective_end_date IS NULL
  AND role_id = (SELECT id FROM role WHERE role_code = 'SCHEME_USER');
UPDATE role SET status = 'INACTIVE' WHERE role_code = 'SCHEME_USER';
