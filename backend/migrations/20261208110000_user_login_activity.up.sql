-- Last sign-in per user, for access reviews and dormant account deactivation.
-- Existing users start their clock now, so none count as dormant on deploy.
CREATE TABLE IF NOT EXISTS user_login_activity (
    user_id bigint PRIMARY KEY REFERENCES "user"(id),
    last_login_at timestamptz,
    tracked_since timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO user_login_activity (user_id) SELECT id FROM "user" ON CONFLICT DO NOTHING;
