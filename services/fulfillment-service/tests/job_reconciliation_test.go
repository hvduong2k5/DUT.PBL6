package tests

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/omamx/fulfillment-service/internal/application"
	d "github.com/omamx/fulfillment-service/internal/domain"
	f "github.com/omamx/fulfillment-service/internal/gen/fulfillment/v1"
	"github.com/omamx/fulfillment-service/internal/worker"
	"google.golang.org/protobuf/encoding/protojson"
	"testing"
)

func TestExhaustedJobReconcilesAfterLeaseLoss(t *testing.T) {
	s, _ := fixture(t)
	ctx := context.Background()
	for _, kind := range []string{"READY_ADMISSION", "MEDIA_VERIFY"} {
		t.Run(kind, func(t *testing.T) {
			id := uuid.NewString()
			_, err := pool.Exec(ctx, `INSERT INTO fulfillment.jobs(job_id,kind,dedupe_key,state,stage,input,execution_attempts,next_run_at,created_at,updated_at)
   VALUES($1,$2,$3,'RETRY_WAIT','TEST','{}',9,'-infinity',now(),now())`, id, kind, "budget:"+id)
			if err != nil {
				t.Fatal(err)
			}
			first, ok, err := s.ClaimJob(ctx, "old", kind)
			if err != nil || !ok || first.ID != id || first.Reconcile {
				t.Fatalf("tenth attempt: %v %v", ok, err)
			}
			if _, err = pool.Exec(ctx, `UPDATE fulfillment.jobs SET lease_until=now()-interval '1 minute' WHERE job_id=$1`, id); err != nil {
				t.Fatal(err)
			}
			next, ok, err := s.ClaimJob(ctx, "new", kind)
			if err != nil || !ok || next.ID != id || !next.Reconcile {
				t.Fatalf("reclaim: %v %v", ok, err)
			}
			if err = s.FinishJob(ctx, "old", first, true, ""); err != nil {
				t.Fatal(err)
			}
			if err = s.FinishJob(ctx, "new", next, false, "UNKNOWN"); err != nil {
				t.Fatal(err)
			}
			assertBudget(t, id, "MANUAL_REVIEW", 10, 1)
		})
	}
}

func assertBudget(t *testing.T, id, want string, executions, observations int) {
	t.Helper()
	var state string
	var actual, checks int
	err := pool.QueryRow(context.Background(), `SELECT state,execution_attempts,reconciliation_attempts FROM fulfillment.jobs WHERE job_id=$1`, id).Scan(&state, &actual, &checks)
	if err != nil || state != want || actual != executions || checks != observations {
		t.Fatalf("state=%s execution=%d reconciliation=%d error=%v", state, actual, checks, err)
	}
}

func TestAdmissionReconciliationRequiresOriginalEvidence(t *testing.T) {
	for _, tc := range []struct{ name, want string }{{"matching", "SUCCEEDED"}, {"other-key", "MANUAL_REVIEW"}, {"changed-hash", "MANUAL_REVIEW"}, {"missing-request", "MANUAL_REVIEW"}} {
		t.Run(tc.name, func(t *testing.T) {
			s, in := fixture(t)
			ctx := context.Background()
			req := &f.AcceptTaskRequest{ContractVersion: d.Contract, OrderId: in.Command.OrderID, Generation: in.Command.Generation, IdempotencyKey: in.Command.Key}
			hash, err := application.ProtoHash(req)
			if err != nil {
				t.Fatal(err)
			}
			in.Command.Hash = hash
			mustTask(t, s, in)
			if tc.name == "other-key" {
				req.IdempotencyKey = uuid.NewString()
			}
			req.RequestHash, err = application.ProtoHash(req)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "changed-hash" {
				req.RequestHash = d.Hash("changed")
			}
			raw, err := protojson.Marshal(req)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "missing-request" {
				raw = nil
			}
			var ready d.Ready
			ready.Data.Order = in.Inputs.OrderID
			ready.Data.Generation = in.Command.Generation
			ready.Data.Digest = in.Inputs.Digest
			body, err := json.Marshal(ready)
			if err != nil {
				t.Fatal(err)
			}
			id := uuid.NewString()
			_, err = pool.Exec(ctx, `INSERT INTO fulfillment.jobs(job_id,kind,dedupe_key,state,stage,order_id,input,original_request,command_key,execution_attempts,next_run_at,created_at,updated_at)
   VALUES($1,'READY_ADMISSION',$2,'MANUAL_REVIEW','ACCEPT',$3,$4,$5,$6,8000,'-infinity',now(),now())`, id, "ready:"+in.Inputs.OrderID+":1", in.Inputs.OrderID, body, raw, req.IdempotencyKey)
			if err != nil {
				t.Fatal(err)
			}
			r := worker.Runtime{Store: s, Service: &application.Service{Store: s}, Owner: "reconciler"}
			r.ReadyStep(ctx)
			assertBudget(t, id, tc.want, 8000, 1)
		})
	}
}

// Any call to an external storage or scanner method will panic.
type noStorageCalls struct{ application.Storage }
type noScanCalls struct{ application.Scanner }

func TestManualMediaObservesDecisionWithoutPromoting(t *testing.T) {
	s, in := fixture(t)
	ctx := context.Background()
	task := mustTask(t, s, in)
	p := principal(task)
	task = change(t, s, p, task, d.Mutation{Action: "AssignTask"})
	task = change(t, s, p, task, d.Mutation{Action: "StartTask"})
	file, err := s.CreateMedia(ctx, p, task.ID, "media-"+uuid.NewString(), d.MediaRequest{PackageID: task.Package.ID, Type: "video/mp4", Size: 100, Hash: d.Hash("fixture")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CompleteMedia(ctx, p, file.ID, "complete-"+uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	var id string
	err = pool.QueryRow(ctx, `UPDATE fulfillment.jobs SET state='MANUAL_REVIEW',execution_attempts=10,next_run_at='-infinity' WHERE dedupe_key=$1 RETURNING job_id::text`, "media:"+file.ID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	r := worker.Runtime{Store: s, Media: &application.Media{Store: s, Storage: noStorageCalls{}, Scanner: noScanCalls{}}, Owner: "observer"}
	r.MediaStep(ctx)
	assertBudget(t, id, "MANUAL_REVIEW", 10, 1)
	file, err = s.File(ctx, file.ID)
	if err != nil || file.Status != "VERIFYING" {
		t.Fatalf("unexpected file decision %s %v", file.Status, err)
	}
	if err = s.FinishMedia(ctx, file, "", "", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE fulfillment.jobs SET next_run_at='-infinity' WHERE job_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	r.MediaStep(ctx)
	assertBudget(t, id, "SUCCEEDED", 10, 2)
	file, err = s.File(ctx, file.ID)
	if err != nil || file.Status != "REJECTED" || file.VerifiedAt != nil {
		t.Fatalf("rejected file decision changed: %s %v", file.Status, err)
	}
}
