package integration_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/hvduong2k5/DUT.PBL6/services/content-service/internal/domain"
	"github.com/hvduong2k5/DUT.PBL6/services/content-service/internal/repository"
	"github.com/hvduong2k5/DUT.PBL6/services/content-service/tests/testhelper"
	"github.com/stretchr/testify/require"
)

func TestAuditOutboxCommitAndRollback(t *testing.T) {
	ctx := context.Background()
	p := database(t)
	applyMigrations(t, p, "up")
	repo := repository.New(p)
	actor := testhelper.Full()
	article, err := domain.NewArticle(testhelper.Content("audit-outbox"), actor, time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, article))

	var events, exported int
	require.NoError(t, p.QueryRow(ctx, `SELECT (SELECT count(*) FROM audit_events WHERE article_id=$1),(SELECT count(*) FROM audit_outbox WHERE aggregate_id=$1)`, article.ID).Scan(&events, &exported))
	require.Equal(t, 1, events)
	require.Equal(t, events, exported, "every local audit event is exported in the same transaction")

	// The outbox payload is evidence: only delivery state may move.
	_, err = p.Exec(ctx, `UPDATE audit_outbox SET payload='{}'::jsonb WHERE aggregate_id=$1`, article.ID)
	require.Error(t, err)
	_, err = p.Exec(ctx, `UPDATE audit_outbox SET status='PUBLISHED',published_at=now() WHERE aggregate_id=$1`, article.ID)
	require.NoError(t, err)

	// A failing outbox insert aborts the whole editorial transaction.
	_, err = p.Exec(ctx, `CREATE FUNCTION reject_audit_outbox() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected audit outbox failure'; END $$;
CREATE TRIGGER reject_audit_outbox BEFORE INSERT ON audit_outbox FOR EACH ROW EXECUTE FUNCTION reject_audit_outbox()`)
	require.NoError(t, err)
	loaded, err := repo.Get(ctx, article.ID)
	require.NoError(t, err)
	_, err = repo.Mutate(ctx, article.ID, loaded.Version, func(a *domain.Article) error {
		return a.Transition("submit", "", actor, time.Now().UTC())
	})
	require.Error(t, err)
	after, err := repo.Get(ctx, article.ID)
	require.NoError(t, err)
	require.Equal(t, loaded.Version, after.Version, "business state rolled back")
	var stillEvents int
	require.NoError(t, p.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE article_id=$1`, article.ID).Scan(&stillEvents))
	require.Equal(t, events, stillEvents, "local audit rolled back")
	require.NoError(t, p.QueryRow(ctx, `SELECT count(*) FROM audit_outbox WHERE aggregate_id=$1`, article.ID).Scan(&exported))
	require.Equal(t, events, exported, "shared audit rolled back")
	_, err = p.Exec(ctx, `DROP TRIGGER reject_audit_outbox ON audit_outbox; DROP FUNCTION reject_audit_outbox()`)
	require.NoError(t, err)

	// The retry commits both the local audit event and the shared outbox event.
	_, err = repo.Mutate(ctx, article.ID, loaded.Version, func(a *domain.Article) error {
		return a.Transition("submit", "", actor, time.Now().UTC())
	})
	require.NoError(t, err)
	require.NoError(t, p.QueryRow(ctx, `SELECT count(*) FROM audit_outbox WHERE aggregate_id=$1 AND status='PENDING'`, article.ID).Scan(&exported))
	require.Equal(t, 1, exported)
	var payload []byte
	require.NoError(t, p.QueryRow(ctx, `SELECT payload FROM audit_outbox WHERE aggregate_id=$1 AND status='PENDING'`, article.ID).Scan(&payload))
	var event map[string]any
	require.NoError(t, json.Unmarshal(payload, &event))
	require.Equal(t, "vn.omama.audit.record.v1", event["type"])
	var topic, partitionKey string
	require.NoError(t, p.QueryRow(ctx, `SELECT topic,partition_key FROM audit_outbox WHERE aggregate_id=$1 AND status='PENDING'`, article.ID).Scan(&topic, &partitionKey))
	require.Equal(t, "audit.events.v1", topic)
	require.Equal(t, article.ID.String(), partitionKey)
}
