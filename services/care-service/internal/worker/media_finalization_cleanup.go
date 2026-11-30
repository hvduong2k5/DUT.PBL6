package worker

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
)

// Tombstones are retained and swept again to cover ambiguous/delayed provider
// writes. No bucket listing or broad prefix deletion is used.
func (w *MediaCleanup) cleanupFinalizations(ctx context.Context) error {
	tx, err := w.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT object_key,source_key,state,source_cleaned,
        source_delete_after <= clock_timestamp()
        FROM media_finalizations WHERE next_cleanup_at <= clock_timestamp()
        ORDER BY next_cleanup_at,object_key LIMIT $1 FOR UPDATE SKIP LOCKED`, w.batchSize)
	if err != nil {
		return err
	}
	type item struct {
		key, source, state string
		cleaned, sourceDue bool
	}
	var items []item
	for rows.Next() {
		var v item
		if err := rows.Scan(&v.key, &v.source, &v.state, &v.cleaned, &v.sourceDue); err != nil {
			rows.Close()
			return err
		}
		items = append(items, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	var cleanupErrors []error
	for _, v := range items {
		failed := false
		if v.state == "PENDING" {
			tag, err := tx.Exec(ctx, `UPDATE media_finalizations SET state='ABANDONED' WHERE object_key=$1 AND state='PENDING' AND publish_before <= clock_timestamp()`, v.key)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				continue
			}
			v.state = "ABANDONED"
		}
		if v.state == "ABANDONED" {
			var referenced bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_files WHERE object_key=$1)`, v.key).Scan(&referenced); err != nil {
				return err
			}
			if referenced {
				cleanupErrors = append(cleanupErrors, domain.ErrConflict)
				failed = true
			} else if err := w.storage.Remove(ctx, v.key); err != nil {
				cleanupErrors = append(cleanupErrors, domain.ErrDependencyUnavailable)
				failed = true
			}
		}
		if v.sourceDue && !failed {
			var referenced bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_files WHERE object_key=$1 AND status NOT IN ('DELETED','EXPIRED'))`, v.source).Scan(&referenced); err != nil {
				return err
			}
			if !referenced {
				if err := w.storage.Remove(ctx, v.source); err != nil {
					cleanupErrors = append(cleanupErrors, domain.ErrDependencyUnavailable)
					failed = true
				} else {
					v.cleaned = true
				}
			}
		}
		// Keep deletion tombstones even after success. Delayed writes are not
		// allowed to publish; later sweeps remove any bytes that arrive late.
		_, err := tx.Exec(ctx, `UPDATE media_finalizations SET source_cleaned=$2,
			next_cleanup_at=clock_timestamp()+CASE WHEN $3 THEN interval '1 minute' ELSE interval '1 hour' END
			WHERE object_key=$1`, v.key, v.cleaned, failed)
		if err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return errors.Join(cleanupErrors...)
}
