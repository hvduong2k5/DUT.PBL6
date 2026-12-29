package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/hvduong2k5/DUT.PBL6/services/traceability-service/internal/config"
	"github.com/hvduong2k5/DUT.PBL6/services/traceability-service/internal/domain"
	"github.com/hvduong2k5/DUT.PBL6/services/traceability-service/internal/infrastructure/postgres"
	"github.com/hvduong2k5/DUT.PBL6/services/traceability-service/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	role := flag.String("runtime-role", "", "existing unprivileged login to grant service DML (optional)")
	enforce := flag.Bool("require-warehouse-writes", false, "permanently reject new profiles without warehouse; use only after upgrading all writers")
	verify := flag.Bool("verify-runtime", false, "check schema and privileges using the runtime DATABASE_URL without applying migrations")
	flag.Parse()
	if err := run(*role, *enforce, *verify); err != nil {
		// Connection errors can embed credentials/host details. Never log raw errors.
		slog.Error("migration failed; check mode, database access, schema checksum and runtime role")
		os.Exit(1)
	}
	if *verify {
		slog.Info("runtime database verified")
		return
	}
	slog.Info("migration completed")
}

func run(role string, enforce, verify bool) error {
	mode, dsn := os.Getenv("APP_MODE"), os.Getenv("DATABASE_URL")
	if !domain.ValidMode(mode) {
		return errors.New("explicit sandbox, integration or production APP_MODE is required")
	}
	if err := config.ValidateDatabaseURL(mode, dsn); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if verify {
		if role != "" || enforce {
			return errors.New("runtime verification cannot grant permissions or change warehouse policy")
		}
		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			return err
		}
		defer pool.Close()
		return postgres.CheckRuntime(ctx, pool, mode)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	if err = migrations.Apply(ctx, conn, mode); err != nil {
		return err
	}
	if role != "" {
		if err = migrations.GrantRuntime(ctx, conn, role); err != nil {
			return err
		}
	}
	if enforce {
		return migrations.RequireWarehouseWrites(ctx, conn)
	}
	return nil
}
