package postgres

import (
	"context"
	"errors"
	"github.com/hvduong2k5/DUT.PBL6/services/content-service/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

func Open(ctx context.Context, c config.Config) (*pgxpool.Pool, error) {
	p, err := pgxpool.ParseConfig(c.DatabaseURL)
	if err != nil {
		return nil, err
	}
	p.MaxConns = c.DBMaxConns
	p.MinConns = c.DBMinConns
	p.MaxConnIdleTime = 5 * time.Minute
	p.MaxConnLifetime = c.DBConnLifetime
	p.ConnConfig.ConnectTimeout = c.DBConnectTimeout
	return pgxpool.NewWithConfig(ctx, p)
}

// Check both connectivity and the service-owned migrations, rather than a ping
// that could report ready against an empty or wrong database. to_regclass needs
// no row and no join; a missing table makes readiness fail.
func Ready(ctx context.Context, p *pgxpool.Pool) error {
	var migrated bool
	err := p.QueryRow(ctx, `SELECT to_regclass('articles') IS NOT NULL
  AND to_regclass('article_revisions') IS NOT NULL
  AND to_regclass('approval_decisions') IS NOT NULL
  AND to_regclass('slug_history') IS NOT NULL
  AND to_regclass('audit_events') IS NOT NULL
  AND to_regclass('idempotency_keys') IS NOT NULL`).Scan(&migrated)
	if err != nil {
		return err
	}
	if !migrated {
		return errors.New("content database schema is not migrated")
	}
	return nil
}
