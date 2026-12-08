package migration_test

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/migration"
	"github.com/moh-uganda/cbhi/backend/migrations"
)

func TestRepositoryMigrationsAreValid(t *testing.T) {
	if err := migration.Validate(migrations.Files); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsMalformedMigrations(t *testing.T) {
	file := &fstest.MapFile{Data: []byte("SELECT 1;")}
	for name, tc := range map[string]struct {
		files fstest.MapFS
		want  string
	}{
		"legacy name":       {fstest.MapFS{"20261020_old.sql": file}, "20261020_old.sql: name must be"},
		"short version":     {fstest.MapFS{"2026_x.up.sql": file, "2026_x.down.sql": file}, "name must be"},
		"uppercase name":    {fstest.MapFS{"20261125000000_Add.up.sql": file, "20261125000000_Add.down.sql": file}, "name must be"},
		"missing down":      {fstest.MapFS{"20261125000000_add.up.sql": file}, "20261125000000_add needs both"},
		"missing up":        {fstest.MapFS{"20261125000000_add.down.sql": file}, "20261125000000_add needs both"},
		"duplicate version": {fstest.MapFS{"20261125000000_a.up.sql": file, "20261125000000_a.down.sql": file, "20261125000000_b.up.sql": file, "20261125000000_b.down.sql": file}, "version 20261125000000 is used by both"},
	} {
		t.Run(name, func(t *testing.T) {
			err := migration.Validate(tc.files)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
	valid := fstest.MapFS{"20261125000000_add.up.sql": file, "20261125000000_add.down.sql": file, "embed.go": file}
	if err := migration.Validate(valid); err != nil {
		t.Fatalf("valid migrations rejected: %v", err)
	}
}

// Argument errors are reported before any connection is attempted, so these
// run without a database.
func TestRunRejectsInvalidArguments(t *testing.T) {
	const unreachable = "postgres://user:pass@127.0.0.1:1/db?sslmode=disable&connect_timeout=1"
	for name, tc := range map[string]struct {
		url  string
		args []string
		want string
	}{
		"no command":         {unreachable, nil, "usage:"},
		"unknown command":    {unreachable, []string{"sideways"}, `unknown command "sideways"`},
		"down without N":     {unreachable, []string{"down"}, "down requires one N argument"},
		"down zero":          {unreachable, []string{"down", "0"}, "N must be a positive integer"},
		"down negative":      {unreachable, []string{"down", "-1"}, "N must be a positive integer"},
		"up not a number":    {unreachable, []string{"up", "all"}, "N must be a positive integer"},
		"up two arguments":   {unreachable, []string{"up", "1", "2"}, "up requires one N argument"},
		"goto without V":     {unreachable, []string{"goto"}, "goto requires one V argument"},
		"force without V":    {unreachable, []string{"force"}, "force requires one V argument"},
		"force below -1":     {unreachable, []string{"force", "-2"}, "V must be a positive integer"},
		"version argument":   {unreachable, []string{"version", "1"}, "version takes no arguments"},
		"unsupported scheme": {"mysql://localhost/db", []string{"version"}, "DATABASE_URL must start with postgres://"},
	} {
		t.Run(name, func(t *testing.T) {
			err := migration.Run(context.Background(), migrations.Files, tc.url, tc.args, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}

// migrationSchema creates a throwaway schema holding the tables the repository
// migrations depend on, and returns a DATABASE_URL that targets it.
func migrationSchema(t *testing.T) string {
	t.Helper()
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1")
	}
	ctx := context.Background()
	base := os.Getenv("DATABASE_URL")
	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	schema := fmt.Sprintf("migration_test_%d", time.Now().UnixNano())
	if _, err := conn.Exec(ctx, fmt.Sprintf(`CREATE SCHEMA %[1]s;
		CREATE TABLE %[1]s."user" (id bigint PRIMARY KEY, username text, is_current boolean DEFAULT TRUE, is_active boolean DEFAULT TRUE, status text DEFAULT 'active');
		-- The data migrations from #52 read and change real scheme and provider
		-- columns, so these copy their structure from the loaded schema.
		CREATE TABLE %[1]s.scheme (LIKE public.scheme INCLUDING DEFAULTS INCLUDING IDENTITY);
		CREATE TABLE %[1]s.policy (id bigint PRIMARY KEY, scheme_id bigint);
		CREATE TABLE %[1]s.provider (LIKE public.provider INCLUDING DEFAULTS INCLUDING IDENTITY);
		CREATE TABLE %[1]s.member (id bigint PRIMARY KEY, created_by text);
		CREATE TABLE %[1]s.policy_member (id bigint PRIMARY KEY, member_id bigint, policy_id bigint, effective_date date, is_current boolean);
		CREATE TABLE %[1]s.service_encounter (id bigint PRIMARY KEY, provider_id bigint);
		CREATE TABLE %[1]s.service_utilization (id bigint PRIMARY KEY, encounter_id bigint);
		CREATE TABLE %[1]s.organisation_unit_hierrachy (id bigint PRIMARY KEY, parent_id bigint, hierarchy_level integer, is_current boolean);
		CREATE TABLE %[1]s.user_organization (id bigint PRIMARY KEY, user_id bigint, organisation_unit_id bigint,
			is_primary boolean, status text, effective_from date, effective_to date);
		CREATE TABLE %[1]s.user_role (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, user_id bigint, role_id bigint,
			organization_id bigint, effective_start_date timestamp, effective_end_date timestamp, is_primary boolean,
			assigned_at timestamp DEFAULT CURRENT_TIMESTAMP, assigned_by text);
		CREATE TABLE %[1]s."group" (id bigint PRIMARY KEY, created_by text);
		CREATE TABLE %[1]s.premium_invoice (id bigint PRIMARY KEY, status text, principal_policy_member_id bigint);
		CREATE TABLE %[1]s.organization (id bigint PRIMARY KEY, code text);
		CREATE TABLE %[1]s.premium_payment (id bigint PRIMARY KEY, premium_invoice_id bigint);
		CREATE TABLE %[1]s.group_member (id bigint PRIMARY KEY, group_id bigint);
		CREATE TABLE %[1]s.role (id bigint GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY, role_code text UNIQUE, role_name text,
			description text, is_current boolean DEFAULT TRUE, created_by text);
		CREATE TABLE %[1]s.privilege (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, privilege_code text UNIQUE,
			privilege_name text, description text, status text, created_by text);
		CREATE TABLE %[1]s.role_privilege (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, role_id bigint, privilege_id bigint,
			effective_start_date timestamp, effective_end_date timestamp, created_by text);`, schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn, err := pgx.Connect(context.Background(), base)
		if err == nil {
			_, _ = conn.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
			_ = conn.Close(context.Background())
		}
	})
	parsed, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func run(t *testing.T, files fstest.MapFS, databaseURL string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	var err error
	if files == nil {
		err = migration.Run(context.Background(), migrations.Files, databaseURL, args, &out)
	} else {
		err = migration.Run(context.Background(), files, databaseURL, args, &out)
	}
	return out.String(), err
}

func TestRepositoryMigrationsUpDownUp(t *testing.T) {
	databaseURL := migrationSchema(t)
	// 20261201000004 (role consolidation) refuses to run down, so going down stops there.
	steps := [][]string{{"up"}, {"up"}, {"down", "2"}, {"up", "1"}, {"up"}, {"goto", "20261201000004"}, {"up"}}
	for _, args := range steps {
		if out, err := run(t, nil, databaseURL, args...); err != nil {
			t.Fatalf("migrate %v: %v\n%s", args, err, out)
		}
	}
	out, err := run(t, nil, databaseURL, "version")
	if err != nil || !strings.Contains(out, "version: 20261204230000") {
		t.Fatalf("got %q (%v), want the latest repository version", out, err)
	}
	// Re-running the two pre-golang-migrate migrations over their own changes must succeed.
	if _, err := run(t, nil, databaseURL, "force", "-1"); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, nil, databaseURL, "up", "2"); err != nil {
		t.Fatalf("re-applying legacy migrations: %v\n%s", err, out)
	}
}

func TestFailedMigrationRollsBackAndMarksDirty(t *testing.T) {
	databaseURL := migrationSchema(t)
	files := fstest.MapFS{
		"20261125000000_good.up.sql":   {Data: []byte("CREATE TABLE good (id int);")},
		"20261125000000_good.down.sql": {Data: []byte("DROP TABLE good;")},
		"20261125000001_bad.up.sql":    {Data: []byte("CREATE TABLE half_done (id int);\nSELECT * FROM missing_table;")},
		"20261125000001_bad.down.sql":  {Data: []byte("DROP TABLE IF EXISTS half_done;")},
	}
	if _, err := run(t, files, databaseURL, "up"); err == nil || !strings.Contains(err.Error(), "missing_table") {
		t.Fatalf("got %v, want the failing statement reported", err)
	}
	if _, err := run(t, files, databaseURL, "up"); err == nil || !strings.Contains(err.Error(), "dirty at version 20261125000001") {
		t.Fatalf("got %v, want dirty guidance", err)
	}

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var good, halfDone bool
	if err := conn.QueryRow(ctx, `SELECT to_regclass('good') IS NOT NULL, to_regclass('half_done') IS NOT NULL`).Scan(&good, &halfDone); err != nil {
		t.Fatal(err)
	}
	if !good || halfDone {
		t.Fatalf("good=%v half_done=%v: the failed file must roll back as one transaction", good, halfDone)
	}

	if out, err := run(t, files, databaseURL, "force", "20261125000000"); err != nil || !strings.Contains(out, "version: 20261125000000") {
		t.Fatalf("force: %q (%v)", out, err)
	}
	if _, err := run(t, files, databaseURL, "down", "5"); err == nil || !strings.Contains(err.Error(), "4 fewer migration(s)") {
		t.Fatalf("got %v, want short-limit report", err)
	}
	if _, err := run(t, files, databaseURL, "down", "1"); err == nil || !strings.Contains(err.Error(), "no applied migrations left") {
		t.Fatalf("got %v, want nothing left to roll back", err)
	}
	if _, err := run(t, files, databaseURL, "goto", "20990101000000"); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("got %v, want unknown version", err)
	}
}
