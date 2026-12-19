// return-intake-status inspects local Care intake metadata. It never retries,
// cancels, releases Order barriers, applies migrations or prints private payloads.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/repository/postgres"
)

func parseQuery(args []string) (postgres.IntakeStatusQuery, error) {
	flags := flag.NewFlagSet("return-intake-status", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	limit := flags.Int("limit", 50, "page size (1-100)")
	caseID := flags.String("case-id", "", "inspect one case UUID")
	after := flags.String("after-case-id", "", "exclusive case UUID cursor")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *limit < 1 || *limit > 100 || (*caseID != "" && *after != "") {
		return postgres.IntakeStatusQuery{}, errors.New("invalid arguments; use --limit 1..100 and either --case-id UUID or --after-case-id UUID")
	}
	query := postgres.IntakeStatusQuery{Limit: *limit}
	for _, field := range []struct {
		value  string
		target *uuid.UUID
	}{{*caseID, &query.CaseID}, {*after, &query.AfterCaseID}} {
		value, target := field.value, field.target
		if value == "" {
			continue
		}
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil || id.String() != value {
			return postgres.IntakeStatusQuery{}, errors.New("case identifiers must be canonical nonzero UUIDs")
		}
		*target = id
	}
	return query, nil
}

func run(ctx context.Context, args []string, dsn string, out io.Writer) error {
	query, err := parseQuery(args)
	if err != nil {
		return err
	}
	if dsn == "" {
		return errors.New("DATABASE_URL is required; use a restricted read-only database account")
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	config.MaxConns = 1
	config.MinConns = 0
	config.ConnConfig.ConnectTimeout = 3 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return errors.New("Care intake status unavailable")
	}
	defer pool.Close()
	report, err := postgres.NewReturnRepository(pool).InspectReturnIntake(ctx, query)
	// Driver errors may contain DSN details, SQL or private JSON. Never emit them.
	if err != nil {
		return errors.New("Care intake status unavailable; verify connectivity, schema and read permissions")
	}
	if err = json.NewEncoder(out).Encode(report); err != nil {
		return errors.New("cannot write intake status report")
	}
	return nil
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := run(ctx, os.Args[1:], os.Getenv("DATABASE_URL"), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
