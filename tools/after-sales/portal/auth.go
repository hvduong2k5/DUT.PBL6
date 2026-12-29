package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
)

const root = "/hau-mai/"
const cookieName = "__Secure-pblqa"

var roles = map[string]string{"buyer": "Khách hàng", "other": "Khách khác", "care": "CSKH", "lead": "Trưởng nhóm CSKH", "exception": "Duyệt ngoại lệ trả hàng", "warehouse": "Thủ kho", "approver": "Kế toán trưởng", "accounting": "Kế toán", "control": "Kiểm soát viên"}

type credential struct{ Hash, OTP string }
type session struct {
	Role, CSRF string
	Actor      uuid.UUID
	At         time.Time
}
type auth struct {
	sync.Mutex
	accounts map[string]credential
	sessions map[string]session
	last     map[string]int64
}

func loadAuth() (*auth, error) {
	raw, e := os.ReadFile("/config/users.json")
	if e != nil {
		return nil, e
	}
	a := &auth{sessions: map[string]session{}, last: map[string]int64{}}
	if e = json.Unmarshal(raw, &a.accounts); e != nil {
		return nil, e
	}
	for role := range roles {
		c := a.accounts[role]
		if len(c.Hash) != 64 || finance(role) && len(c.OTP) != 32 {
			return nil, fmt.Errorf("missing QA account")
		}
	}
	return a, nil
}
func finance(role string) bool {
	return role == "accounting" || role == "control" || role == "approver"
}
func token() string { b := make([]byte, 32); rand.Read(b); return hex.EncodeToString(b) }
func otp(key string, tick int64) string {
	secret, _ := base32.StdEncoding.DecodeString(key)
	m := hmac.New(sha1.New, secret)
	binary.Write(m, binary.BigEndian, tick)
	sum := m.Sum(nil)
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[sum[19]&15:])&0x7fffffff)%1000000)
}
func actorID(role string) uuid.UUID { return uuid.NewSHA1(uuid.NameSpaceURL, []byte("qa/roles/"+role)) }
func (a *auth) authenticate(w http.ResponseWriter, r *http.Request, owner uuid.UUID) session {
	a.Lock()
	defer a.Unlock()
	now := time.Now()
	for k, s := range a.sessions {
		if now.Sub(s.At) > 14*time.Minute {
			delete(a.sessions, k)
		}
	}
	var key string
	if c, e := r.Cookie(cookieName); e == nil {
		key = c.Value
	}
	if r.Method != "POST" {
		return a.sessions[key]
	}
	action := r.PostFormValue("action")
	if action == "login" {
		role := r.PostFormValue("role")
		c, ok := a.accounts[role]
		h := sha256.Sum256([]byte(r.PostFormValue("password")))
		if !ok || roles[role] == "" || subtle.ConstantTimeCompare([]byte(c.Hash), []byte(hex.EncodeToString(h[:]))) != 1 {
			return session{}
		}
		if finance(role) {
			tick := now.Unix() / 30
			if a.last[role] >= tick || subtle.ConstantTimeCompare([]byte(otp(c.OTP, tick)), []byte(r.PostFormValue("otp"))) != 1 {
				return session{}
			}
			a.last[role] = tick
		}
		s := session{role, token(), actorID(role), now}
		if role == "buyer" {
			s.Actor = owner
		}
		delete(a.sessions, key)
		key = token()
		a.sessions[key] = s
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: key, Path: root, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: 840})
		return s
	}
	s := a.sessions[key]
	if s.CSRF == "" || r.PostFormValue("csrf") != s.CSRF {
		return session{}
	}
	if action == "logout" {
		delete(a.sessions, key)
		http.SetCookie(w, &http.Cookie{Name: cookieName, Path: root, Secure: true, HttpOnly: true, MaxAge: -1})
	}
	return s
}
