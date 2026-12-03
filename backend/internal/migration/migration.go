// Package migration applies the embedded SQL migrations with golang-migrate.
package migration

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // registers the pgx5:// driver
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

const Usage = `usage: api migrate <command>

commands:
  up [N]       apply all pending migrations, or the next N
  down N       roll back the last N migrations (N is required)
  goto V       migrate up or down to version V
  version      print the current version and whether it is dirty
  force V      set the version to V without running SQL, after fixing a
               failed migration by hand (V = -1 clears the version)`

var fileName = regexp.MustCompile(`^([0-9]{14})_([a-z0-9_]+)\.(up|down)\.sql$`)

// Validate checks that every migration is named <14-digit version>_<name>
// with matching .up.sql and .down.sql files, and that versions are unique.
func Validate(files fs.FS) error {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	type pair struct {
		name     string
		up, down bool
	}
	versions := map[string]*pair{}
	var problems []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		match := fileName.FindStringSubmatch(entry.Name())
		if match == nil {
			problems = append(problems, entry.Name()+": name must be <YYYYMMDDHHMMSS>_<lower_snake_name>.(up|down).sql")
			continue
		}
		p, ok := versions[match[1]]
		if !ok {
			p = &pair{name: match[2]}
			versions[match[1]] = p
		} else if p.name != match[2] {
			problems = append(problems, fmt.Sprintf("version %s is used by both %q and %q", match[1], p.name, match[2]))
		}
		if match[3] == "up" {
			p.up = true
		} else {
			p.down = true
		}
	}
	for version, p := range versions {
		if !p.up || !p.down {
			problems = append(problems, fmt.Sprintf("%s_%s needs both .up.sql and .down.sql files", version, p.name))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return errors.New("invalid migrations:\n  " + strings.Join(problems, "\n  "))
	}
	return nil
}

// Run executes a migrate command against databaseURL using the given files.
func Run(ctx context.Context, files fs.FS, databaseURL string, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(Usage)
	}
	if err := Validate(files); err != nil {
		return err
	}
	command, rest := args[0], args[1:]
	number := func(name string, allowNegative bool) (int, error) {
		if len(rest) != 1 {
			return 0, fmt.Errorf("%s requires one %s argument\n\n%s", command, name, Usage)
		}
		value, err := strconv.Atoi(rest[0])
		if err != nil || (value <= 0 && !(allowNegative && value == -1)) {
			return 0, fmt.Errorf("%s: %s must be a positive integer, got %q", command, name, rest[0])
		}
		return value, nil
	}

	var action func(*migrate.Migrate) error
	switch command {
	case "up":
		action = func(m *migrate.Migrate) error { return m.Up() }
		if len(rest) > 0 {
			n, err := number("N", false)
			if err != nil {
				return err
			}
			action = func(m *migrate.Migrate) error { return m.Steps(n) }
		}
	case "down":
		n, err := number("N", false)
		if err != nil {
			return err
		}
		action = func(m *migrate.Migrate) error { return m.Steps(-n) }
	case "goto":
		v, err := number("V", false)
		if err != nil {
			return err
		}
		action = func(m *migrate.Migrate) error { return m.Migrate(uint(v)) }
	case "force":
		v, err := number("V", true)
		if err != nil {
			return err
		}
		action = func(m *migrate.Migrate) error { return m.Force(v) }
	case "version":
		if len(rest) != 0 {
			return fmt.Errorf("version takes no arguments\n\n%s", Usage)
		}
		action = func(*migrate.Migrate) error { return nil }
	default:
		return fmt.Errorf("unknown command %q\n\n%s", command, Usage)
	}
	url, err := driverURL(databaseURL)
	if err != nil {
		return err
	}

	source, err := iofs.New(files, ".")
	if err != nil {
		return fmt.Errorf("open migrations: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, url)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer m.Close()
	m.Log = logger{out}
	// Stop between migrations on interrupt, rather than mid-file.
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		select {
		case <-ctx.Done():
			select {
			case m.GracefulStop <- true:
			default:
			}
		case <-finished:
		}
	}()

	err = action(m)
	if errors.Is(err, fs.ErrNotExist) {
		// golang-migrate reports a step past the first or last migration, or an
		// unknown target version, as a missing file.
		switch command {
		case "up":
			err = migrate.ErrNoChange
		case "down":
			return errors.New("down: no applied migrations left to roll back")
		case "goto":
			return fmt.Errorf("goto: version %s does not exist", rest[0])
		}
	}
	if errors.Is(err, migrate.ErrNoChange) {
		fmt.Fprintln(out, "no change: database is already at the requested version")
		err = nil
	}
	var short migrate.ErrShortLimit
	if errors.As(err, &short) {
		// The available migrations were applied; report where that left the database.
		if versionErr := printVersion(m, out); versionErr != nil {
			return versionErr
		}
		return fmt.Errorf("%s: %d fewer migration(s) were available than requested", command, short.Short)
	}
	if err != nil {
		var dirty migrate.ErrDirty
		if errors.As(err, &dirty) {
			return fmt.Errorf("database is dirty at version %d: a migration failed part-way. Fix the schema by hand, then run `force %d` (if the migration's changes are fully applied) or `force <previous version>` (if they are not)", dirty.Version, dirty.Version)
		}
		return fmt.Errorf("%s: %w", command, err)
	}
	return printVersion(m, out)
}

func printVersion(m *migrate.Migrate, out io.Writer) error {
	version, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		fmt.Fprintln(out, "version: none (no migrations applied)")
		return nil
	}
	if err != nil {
		return fmt.Errorf("read version: %w", err)
	}
	if dirty {
		fmt.Fprintf(out, "version: %d (dirty: the last migration failed part-way)\n", version)
		return fmt.Errorf("database is dirty at version %d", version)
	}
	fmt.Fprintf(out, "version: %d\n", version)
	return nil
}

// driverURL points a postgres:// URL at golang-migrate's pgx v5 driver.
func driverURL(databaseURL string) (string, error) {
	for _, scheme := range []string{"postgres://", "postgresql://"} {
		if strings.HasPrefix(databaseURL, scheme) {
			return "pgx5://" + strings.TrimPrefix(databaseURL, scheme), nil
		}
	}
	if strings.HasPrefix(databaseURL, "pgx5://") {
		return databaseURL, nil
	}
	return "", errors.New("DATABASE_URL must start with postgres:// or postgresql://")
}

type logger struct{ out io.Writer }

func (l logger) Printf(format string, v ...any) {
	message := fmt.Sprintf(format, v...)
	if !strings.HasSuffix(message, "\n") {
		message += "\n"
	}
	fmt.Fprint(l.out, message)
}

func (l logger) Verbose() bool { return false }
