DO $$
BEGIN
    RAISE EXCEPTION 'Role consolidation cannot be reversed automatically. Restore the pre-migration database backup.';
END;
$$;
