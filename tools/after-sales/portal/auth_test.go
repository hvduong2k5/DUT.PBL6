package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSessionIsBoundToAuthenticatedRoleAndCSRF(t *testing.T) {
	secret := token()
	hash := sha256.Sum256([]byte(secret))
	a := auth{accounts: map[string]credential{"buyer": {Hash: hex.EncodeToString(hash[:])}}, sessions: map[string]session{}}
	owner := uuid.New()
	req := func(v url.Values) *http.Request {
		r := httptest.NewRequest("POST", "https://pbl.npanhbao.dev/hau-mai/", strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		return r
	}
	w := httptest.NewRecorder()
	s := a.authenticate(w, req(url.Values{"action": {"login"}, "role": {"buyer"}, "password": {secret}}), owner)
	if s.Actor != owner || s.Role != "buyer" {
		t.Fatal("owner binding")
	}
	cookie := w.Result().Cookies()[0]
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != root {
		t.Fatal("invalid cookie scope")
	}
	post := func(csrf string) session {
		r := req(url.Values{"role": {"control"}, "action": {"verify"}, "csrf": {csrf}})
		r.AddCookie(cookie)
		return a.authenticate(httptest.NewRecorder(), r, owner)
	}
	if post("").Role != "" || post("expired").Role != "" {
		t.Fatal("invalid csrf accepted")
	}
	if post(s.CSRF).Role != "buyer" {
		t.Fatal("role override")
	}
	s.At = time.Now().Add(-15 * time.Minute)
	a.sessions[cookie.Value] = s
	if post(s.CSRF).Role != "" {
		t.Fatal("expired session accepted")
	}
}
func TestCrossOriginRequestIsRejected(t *testing.T) {
	r := httptest.NewRequest("POST", "https://pbl.npanhbao.dev/hau-mai/", nil)
	r.Header.Set("Origin", "https://example.org")
	w := httptest.NewRecorder()
	new(app).ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("cross-origin action allowed")
	}
}
