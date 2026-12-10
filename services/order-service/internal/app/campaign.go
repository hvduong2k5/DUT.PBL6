package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// A campaign token is uuid.expiry.hex-HMAC. Checkout treats it as optional metadata.
func verifiedCampaign(token string, now time.Time) string {
	secret := os.Getenv("ORDER_CAMPAIGN_TOKEN_SECRET")
	if len(secret) < 32 || len(token) > 128 {
		return ""
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	campaign, err := uuid.Parse(parts[0])
	if err != nil || campaign == uuid.Nil || campaign.String() != parts[0] {
		return ""
	}
	expires, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || expires <= now.Unix() {
		return ""
	}
	signature, err := hex.DecodeString(parts[2])
	if err != nil {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return ""
	}
	return campaign.String()
}
