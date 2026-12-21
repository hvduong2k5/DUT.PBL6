package returninspection

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

const DisposalView = "RETURN_GOODS_DISPOSITION_VIEW"
const DisposalPropose = "RETURN_GOODS_DISPOSITION_PROPOSE"
const DisposalApprove = "RETURN_GOODS_DISPOSITION_APPROVE"

type DisposalRepository interface {
	DisposalRead(context.Context, string, string, string, string) (DisposalContext, error)
	ProposeDisposal(context.Context, string, string, string, string, string, DisposalProposalCommand) (DisposalCommandReceipt, bool, error)
	DecideDisposal(context.Context, string, string, string, string, string, string, DisposalDecisionCommand) (DisposalCommandReceipt, bool, error)
	CompleteDisposal(context.Context, string, string, string, string, string, string, DisposalCompletionCommand) (DisposalCommandReceipt, bool, error)
}

func DisposalSettings(flag, warehouse, address string) (bool, error) {
	if flag != "" && flag != "true" && flag != "false" {
		return false, errors.New("INVENTORY_RETURN_DISPOSAL_ENABLED must be true or false")
	}
	enabled, err := GoodsSettings(flag, warehouse, address)
	if err != nil {
		return false, fmt.Errorf("return disposal requires pinned warehouse and private admin bind: %w", err)
	}
	return enabled, nil
}
func disposalActor(o GoodsOptions, r *http.Request, execute string) (string, int) {
	actor, status := o.actorPermissions(r, DisposalView, execute)
	if status != 0 || r.Method != "POST" {
		return actor, status
	}
	// actorPermissions verified signature, issuer/audience, claims and duplicate
	// keys already. Disposal writes deliberately do not accept GLOBAL authority.
	parts := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", 401
	}
	var claims goodsClaims
	if json.Unmarshal(raw, &claims) != nil {
		return "", 401
	}
	for _, grant := range claims.Grants {
		if grant == execute+"#WAREHOUSE#"+o.WarehouseID {
			return actor, 0
		}
	}
	return "", 403
}
func DisposalHandler(store DisposalRepository, o GoodsOptions) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", uuid.NewString())
		if !o.Enabled {
			failure(w, 404, "NOT_FOUND")
			return
		}
		if !UUID(o.WarehouseID) || o.Key == nil || o.Key.N == nil || o.Key.N.BitLen() < 2048 || o.Key.E < 3 || o.Key.E%2 == 0 || o.Issuer == "" || o.Audience == "" {
			failure(w, 503, "DEPENDENCY_UNAVAILABLE")
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, GoodsPath), "/")
		execute := DisposalPropose
		if len(parts) == 4 && parts[1] == "disposal-proposals" && parts[3] == "decision" {
			execute = DisposalApprove
		}
		actor, status := disposalActor(o, r, execute)
		if status != 0 {
			code := "FORBIDDEN"
			if status == 401 {
				code = "UNAUTHENTICATED"
				w.Header().Set("WWW-Authenticate", "Bearer")
			}
			failure(w, status, code)
			return
		}
		read := len(parts) == 2 && parts[1] == "disposal"
		propose := len(parts) == 2 && parts[1] == "disposal-proposals"
		decide := len(parts) == 4 && parts[1] == "disposal-proposals" && UUID(parts[2]) && parts[3] == "decision"
		complete := len(parts) == 4 && parts[1] == "disposal-proposals" && UUID(parts[2]) && parts[3] == "completion"
		if !strings.HasPrefix(r.URL.Path, GoodsPath) || len(parts) < 1 || !UUID(parts[0]) || (!read && !propose && !decide && !complete) || r.URL.EscapedPath() != r.URL.Path {
			failure(w, 404, "NOT_FOUND")
			return
		}
		if r.URL.RawQuery != "" || r.URL.ForceQuery {
			failure(w, 400, "INVALID_ARGUMENT")
			return
		}
		method := "POST"
		if read {
			method = "GET"
		}
		if r.Method != method {
			w.Header().Set("Allow", method)
			failure(w, 405, "METHOD_NOT_ALLOWED")
			return
		}
		fail := func(err error) {
			switch {
			case errors.Is(err, ErrGoodsForbidden):
				failure(w, 403, "FORBIDDEN")
			case errors.Is(err, ErrDisposalState):
				failure(w, 409, "STATE_CONFLICT")
			default:
				handleError(w, err)
			}
		}
		trace := w.Header().Get("X-Request-Id")
		if read {
			if r.Body != nil {
				raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1))
				if err != nil || len(raw) > 0 {
					failure(w, 400, "INVALID_ARGUMENT")
					return
				}
			}
			out, err := store.DisposalRead(r.Context(), parts[0], o.WarehouseID, actor, trace)
			if err != nil {
				fail(err)
				return
			}
			send(w, 200, out)
			return
		}
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
			failure(w, 415, "UNSUPPORTED_MEDIA_TYPE")
			return
		}
		key := r.Header.Get("Idempotency-Key")
		if len(r.Header.Values("Idempotency-Key")) != 1 || !Key(key) || strings.Contains(key, ",") {
			failure(w, 400, "IDEMPOTENCY_KEY_REQUIRED")
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
		if err != nil {
			var large *http.MaxBytesError
			if errors.As(err, &large) {
				failure(w, 413, "REQUEST_TOO_LARGE")
			} else {
				failure(w, 400, "INVALID_ARGUMENT")
			}
			return
		}
		var out DisposalCommandReceipt
		var created bool
		if propose {
			c, e := decodeDisposalProposal(raw)
			if e != nil {
				failure(w, 400, "INVALID_ARGUMENT")
				return
			}
			out, created, err = store.ProposeDisposal(r.Context(), parts[0], o.WarehouseID, actor, key, trace, c)
		} else if complete {
			c, e := decodeDisposalCompletion(raw)
			if e != nil {
				failure(w, 400, "INVALID_ARGUMENT")
				return
			}
			out, created, err = store.CompleteDisposal(r.Context(), parts[0], o.WarehouseID, actor, key, trace, parts[2], c)
		} else {
			c, e := decodeDisposalDecision(raw)
			if e != nil {
				failure(w, 400, "INVALID_ARGUMENT")
				return
			}
			out, created, err = store.DecideDisposal(r.Context(), parts[0], o.WarehouseID, actor, key, trace, parts[2], c)
		}
		if err != nil {
			fail(err)
			return
		}
		status = 200
		if created {
			status = 201
		}
		send(w, status, out)
	})
}
