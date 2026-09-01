package sigverify

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// VerifyStripe verifies Stripe webhook signature.
// Header format: t=<timestamp>,v1=<hex_signature>
// Signed payload: "{timestamp}.{body}"
func VerifyStripe(secret, sigHeader string, body []byte, toleranceSeconds int64) error {
	secret = strings.TrimPrefix(secret, "whsec_")

	timestamp, signature, err := parseStripeHeader(sigHeader)
	if err != nil {
		return fmt.Errorf("parse signature: %w", err)
	}

	if toleranceSeconds > 0 {
		now := time.Now().Unix()
		if now-timestamp > toleranceSeconds || timestamp-now > toleranceSeconds {
			return errors.New("timestamp outside tolerance window")
		}
	}

	signedPayload := fmt.Sprintf("%d.%s", timestamp, string(body))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signedPayload))
	expected := hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(signature), []byte(expected)) {
		return errors.New("signature mismatch")
	}

	return nil
}

// VerifyGitHub verifies GitHub webhook signature.
// Header format: sha256=<hex_signature>
// Signed payload: raw body
func VerifyGitHub(secret, sigHeader string, body []byte) error {
	secret = strings.TrimPrefix(secret, "whsec_")

	if !strings.HasPrefix(sigHeader, "sha256=") {
		return errors.New("invalid signature format: expected sha256=<hex>")
	}
	signature := strings.TrimPrefix(sigHeader, "sha256=")

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(signature), []byte(expected)) {
		return errors.New("signature mismatch")
	}

	return nil
}

// VerifySlack verifies Slack webhook signature.
// Header format: v0=<hex_signature>
// Signed payload: "v0:{timestamp}:{body}"
func VerifySlack(secret, sigHeader, timestampHeader string, body []byte, toleranceSeconds int64) error {
	secret = strings.TrimPrefix(secret, "whsec_")

	if !strings.HasPrefix(sigHeader, "v0=") {
		return errors.New("invalid signature format: expected v0=<hex>")
	}
	signature := strings.TrimPrefix(sigHeader, "v0=")

	ts, err := strconv.ParseInt(timestampHeader, 10, 64)
	if err != nil {
		return fmt.Errorf("parse timestamp: %w", err)
	}

	if toleranceSeconds > 0 {
		now := time.Now().Unix()
		if now-ts > toleranceSeconds || ts-now > toleranceSeconds {
			return errors.New("timestamp outside tolerance window")
		}
	}

	signedPayload := fmt.Sprintf("v0:%d:%s", ts, string(body))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signedPayload))
	expected := hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(signature), []byte(expected)) {
		return errors.New("signature mismatch")
	}

	return nil
}

// VerifyCustom verifies custom webhook signature (same format as GitHub).
func VerifyCustom(secret, sigHeader string, body []byte) error {
	return VerifyGitHub(secret, sigHeader, body)
}

// Verify dispatches to the provider-specific verification function.
func Verify(provider, secret, sigHeader, timestampHeader string, body []byte, toleranceSeconds int64) error {
	switch provider {
	case "stripe":
		return VerifyStripe(secret, sigHeader, body, toleranceSeconds)
	case "github":
		return VerifyGitHub(secret, sigHeader, body)
	case "slack":
		return VerifySlack(secret, sigHeader, timestampHeader, body, toleranceSeconds)
	case "custom":
		return VerifyCustom(secret, sigHeader, body)
	default:
		return fmt.Errorf("unknown provider: %s", provider)
	}
}

// VerifyWithRotation verifies signature with secret rotation support.
// Tries current secret first, then previous secret if within grace period.
func VerifyWithRotation(provider, secret, previousSecret, sigHeader, timestampHeader string, body []byte, toleranceSeconds int64, gracePeriod time.Duration, secretRotatedAt *time.Time) error {
	if err := Verify(provider, secret, sigHeader, timestampHeader, body, toleranceSeconds); err == nil {
		return nil
	}

	if previousSecret != "" && secretRotatedAt != nil {
		if time.Since(*secretRotatedAt) < gracePeriod {
			if err := Verify(provider, previousSecret, sigHeader, timestampHeader, body, toleranceSeconds); err == nil {
				return nil
			}
		}
	}

	return errors.New("signature verification failed")
}

func parseStripeHeader(sigHeader string) (int64, string, error) {
	var timestamp int64
	var signature string

	parts := strings.Split(sigHeader, ",")
	for _, p := range parts {
		if after, ok := strings.CutPrefix(p, "t="); ok {
			ts, err := strconv.ParseInt(after, 10, 64)
			if err != nil {
				return 0, "", fmt.Errorf("parse timestamp: %w", err)
			}
			timestamp = ts
		} else if after, ok := strings.CutPrefix(p, "v1="); ok {
			signature = after
		}
	}

	if timestamp == 0 || signature == "" {
		return 0, "", errors.New("invalid signature header: missing t= or v1=")
	}

	return timestamp, signature, nil
}
