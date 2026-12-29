package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestVerifiedCampaignRejectsExpiredAndAlteredTokens(t *testing.T) {
	campaign := "1388ed13-9188-4cfd-90a1-af3e2f3f0c5a"
	secret := strings.Repeat("x", 32)
	t.Setenv("ORDER_CAMPAIGN_TOKEN_SECRET", secret)
	now := time.Unix(1800000000, 0)
	payload := campaign + "." + strconv.FormatInt(now.Unix()+60, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	token := payload + "." + hex.EncodeToString(mac.Sum(nil))
	if got := verifiedCampaign(token, now); got != campaign {
		t.Fatalf("verified campaign = %q", got)
	}
	if verifiedCampaign(token, now.Add(time.Minute)) != "" || verifiedCampaign("2"+token[1:], now) != "" {
		t.Fatal("expired or tampered campaign was accepted")
	}
}
