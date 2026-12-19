package returninspection

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type GoodsRepository interface {
	GoodsRead(context.Context, string, string, string, string) (GoodsContext, error)
	GoodsReceive(context.Context, string, string, string, string, string, GoodsCommand) (GoodsReceipt, bool, error)
}
type GoodsOptions struct {
	Enabled          bool
	WarehouseID      string
	Key              *rsa.PublicKey
	Issuer, Audience string
}

// A fixed reviewed receiving location, not a SKU/material or caller-provided route.
func GoodsSettings(flag, warehouse, address string) (bool, error) {
	if flag != "" && flag != "true" && flag != "false" {
		return false, errors.New("INVENTORY_RETURN_GOODS_ENABLED must be true or false")
	}
	if flag != "true" {
		return false, nil
	}
	host, port, e := net.SplitHostPort(address)
	n, numberError := strconv.Atoi(port)
	ip := net.ParseIP(host)
	if !UUID(warehouse) || e != nil || numberError != nil || n < 1 || n > 65535 || host != "" && host != "0.0.0.0" && host != "::" && (ip == nil || !ip.IsPrivate() && !ip.IsLoopback()) {
		return false, errors.New("return goods require a configured warehouse UUID and private admin bind")
	}
	return true, nil
}

type goodsClaims struct {
	jwt.RegisteredClaims
	User          string   `json:"user_id"`
	PrincipalType string   `json:"principal_type"`
	Grants        []string `json:"permission_grants"`
}

func (o GoodsOptions) actor(r *http.Request) (string, int) {
	return o.actorPermissions(r, "RETURN_GOODS_VIEW", "RETURN_GOODS_RECEIVE")
}

// Reuse verified JWT parsing, not the receiving permissions, for additive APIs.
func (o GoodsOptions) actorPermissions(r *http.Request, view, execute string) (string, int) {
	header := r.Header.Get("Authorization")
	if o.Key == nil || o.Key.N == nil || o.Key.N.BitLen() < 2048 || o.Key.E < 3 || o.Key.E%2 == 0 || o.Issuer == "" || o.Audience == "" || len(r.Header.Values("Authorization")) != 1 || !strings.HasPrefix(header, "Bearer ") || len(header) > 16384 {
		return "", 401
	}
	raw := strings.TrimPrefix(header, "Bearer ")
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return "", 401
	}
	for _, segment := range parts[:2] {
		data, e := base64.RawURLEncoding.DecodeString(segment)
		if e != nil || UniqueJSON(data) != nil {
			return "", 401
		}
	}
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var fields map[string]json.RawMessage
	if json.Unmarshal(payload, &fields) != nil {
		return "", 401
	}
	for name := range fields {
		switch strings.ToLower(name) {
		case "iss", "aud", "sub", "exp", "iat", "nbf", "jti", "user_id", "principal_type", "permission_grants":
			if name != strings.ToLower(name) {
				return "", 401
			}
		}
	}
	c := &goodsClaims{}
	token, e := jwt.ParseWithClaims(raw, c, func(*jwt.Token) (any, error) { return o.Key, nil }, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer(o.Issuer), jwt.WithAudience(o.Audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithLeeway(30*time.Second))
	if e != nil || token == nil || !token.Valid || c.Subject == "" || len(c.Subject) > 255 || strings.ContainsRune(c.Subject, 0) || c.IssuedAt == nil || c.ExpiresAt == nil || c.IssuedAt.After(c.ExpiresAt.Time) || c.NotBefore != nil && c.NotBefore.After(c.ExpiresAt.Time) {
		return "", 401
	}
	if token.Header["typ"] != "JWT" && token.Header["typ"] != "at+jwt" {
		return "", 401
	}
	if !UUID(c.User) || c.PrincipalType != "EMPLOYEE" {
		return "", 403
	}
	grant := func(permission string) bool {
		for _, g := range c.Grants {
			if g == permission+"#GLOBAL" || g == permission+"#WAREHOUSE#"+o.WarehouseID {
				return true
			}
		}
		return false
	}
	if !grant(view) || r.Method == "POST" && !grant(execute) {
		return "", 403
	}
	return c.User, 0
}
func GoodsHandler(store GoodsRepository, o GoodsOptions) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", uuid.NewString())
		if !o.Enabled {
			failure(w, 404, "NOT_FOUND")
			return
		}
		if !UUID(o.WarehouseID) {
			failure(w, 503, "DEPENDENCY_UNAVAILABLE")
			return
		}
		actor, status := o.actor(r)
		if status != 0 {
			code := "FORBIDDEN"
			if status == 401 {
				code = "UNAUTHENTICATED"
				w.Header().Set("WWW-Authenticate", "Bearer")
			}
			failure(w, status, code)
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, GoodsPath), "/")
		if !strings.HasPrefix(r.URL.Path, GoodsPath) || len(parts) != 2 || !UUID(parts[0]) || parts[1] != "goods-receipt" || r.URL.EscapedPath() != r.URL.Path {
			failure(w, 404, "NOT_FOUND")
			return
		}
		if r.URL.RawQuery != "" || r.URL.ForceQuery {
			failure(w, 400, "INVALID_ARGUMENT")
			return
		}
		if r.Method != "GET" && r.Method != "POST" {
			w.Header().Set("Allow", "GET, POST")
			failure(w, 405, "METHOD_NOT_ALLOWED")
			return
		}
		fail := func(e error) {
			if errors.Is(e, ErrGoodsForbidden) {
				failure(w, 403, "FORBIDDEN")
			} else {
				handleError(w, e)
			}
		}
		if r.Method == "GET" {
			if r.Body != nil {
				raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 1))
				if e != nil || len(raw) > 0 {
					failure(w, 400, "INVALID_ARGUMENT")
					return
				}
			}
			value, e := store.GoodsRead(r.Context(), parts[0], o.WarehouseID, actor, w.Header().Get("X-Request-Id"))
			if e != nil {
				fail(e)
				return
			}
			send(w, 200, value)
			return
		}
		media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if e != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
			failure(w, 415, "UNSUPPORTED_MEDIA_TYPE")
			return
		}
		key := r.Header.Get("Idempotency-Key")
		if len(r.Header.Values("Idempotency-Key")) != 1 || !Key(key) {
			failure(w, 400, "IDEMPOTENCY_KEY_REQUIRED")
			return
		}
		raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
		if e != nil {
			var large *http.MaxBytesError
			if errors.As(e, &large) {
				failure(w, 413, "REQUEST_TOO_LARGE")
			} else {
				failure(w, 400, "INVALID_ARGUMENT")
			}
			return
		}
		command, e := decodeGoods(raw)
		if e != nil {
			failure(w, 400, "INVALID_ARGUMENT")
			return
		}
		value, created, e := store.GoodsReceive(r.Context(), parts[0], o.WarehouseID, actor, key, w.Header().Get("X-Request-Id"), command)
		if e != nil {
			fail(e)
			return
		}
		status = 200
		if created {
			status = 201
		}
		send(w, status, value)
	})
}
