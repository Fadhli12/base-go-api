package sigverify

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"time"
)

func signStripe(secret string, ts int64, body []byte) string {
	signedPayload := fmt.Sprintf("%d.%s", ts, string(body))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signedPayload))
	sig := hex.EncodeToString(mac.Sum(nil))
	return fmt.Sprintf("t=%d,v1=%s", ts, sig)
}

func signGitHub(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func signSlack(secret string, ts int64, body []byte) string {
	signedPayload := fmt.Sprintf("v0:%d:%s", ts, string(body))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signedPayload))
	return "v0=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyStripe_Valid(t *testing.T) {
	secret := "test_secret"
	body := []byte(`{"event":"payment.success"}`)
	ts := time.Now().Unix()
	sig := signStripe(secret, ts, body)

	if err := VerifyStripe("whsec_"+secret, sig, body, 300); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestVerifyStripe_InvalidSignature(t *testing.T) {
	secret := "test_secret"
	body := []byte(`{"event":"test"}`)
	ts := time.Now().Unix()
	sig := signStripe("wrong_secret", ts, body)

	if err := VerifyStripe("whsec_"+secret, sig, body, 300); err == nil {
		t.Fatal("expected error for invalid signature, got nil")
	}
}

func TestVerifyStripe_TimestampOutsideTolerance(t *testing.T) {
	secret := "test_secret"
	body := []byte(`{"event":"test"}`)
	ts := time.Now().Unix() - 99999
	sig := signStripe(secret, ts, body)

	if err := VerifyStripe("whsec_"+secret, sig, body, 300); err == nil {
		t.Fatal("expected error for stale timestamp, got nil")
	}
}

func TestVerifyStripe_StripsWhsecPrefix(t *testing.T) {
	secret := "my_secret"
	body := []byte(`{"event":"test"}`)
	ts := time.Now().Unix()
	sig := signStripe(secret, ts, body)

	if err := VerifyStripe("whsec_"+secret, sig, body, 300); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestVerifyGitHub_Valid(t *testing.T) {
	secret := "test_secret"
	body := []byte(`{"action":"opened"}`)
	sig := signGitHub(secret, body)

	if err := VerifyGitHub(secret, sig, body); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestVerifyGitHub_InvalidFormat(t *testing.T) {
	if err := VerifyGitHub("secret", "invalid_header", []byte("body")); err == nil {
		t.Fatal("expected error for invalid format, got nil")
	}
}

func TestVerifyGitHub_TamperedBody(t *testing.T) {
	secret := "test_secret"
	body := []byte(`{"action":"opened"}`)
	sig := signGitHub(secret, body)

	if err := VerifyGitHub(secret, sig, []byte(`{"action":"closed"}`)); err == nil {
		t.Fatal("expected error for tampered body, got nil")
	}
}

func TestVerifySlack_Valid(t *testing.T) {
	secret := "test_secret"
	body := []byte(`{"type":"event_callback"}`)
	ts := time.Now().Unix()
	sig := signSlack(secret, ts, body)

	if err := VerifySlack(secret, sig, fmt.Sprintf("%d", ts), body, 300); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestVerifySlack_InvalidFormat(t *testing.T) {
	if err := VerifySlack("secret", "invalid", "123", []byte("body"), 300); err == nil {
		t.Fatal("expected error for invalid format, got nil")
	}
}

func TestVerifySlack_StaleTimestamp(t *testing.T) {
	secret := "test_secret"
	body := []byte(`{"type":"event"}`)
	ts := time.Now().Unix() - 99999
	sig := signSlack(secret, ts, body)

	if err := VerifySlack(secret, sig, fmt.Sprintf("%d", ts), body, 300); err == nil {
		t.Fatal("expected error for stale timestamp, got nil")
	}
}

func TestVerifyCustom_DelegatesToGitHub(t *testing.T) {
	secret := "test_secret"
	body := []byte(`{"event":"custom"}`)
	sig := signGitHub(secret, body)

	if err := VerifyCustom(secret, sig, body); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestVerify_DispatchesCorrectly(t *testing.T) {
	secret := "test_secret"
	body := []byte(`{"event":"test"}`)

	// Stripe
	ts := time.Now().Unix()
	stripeSig := signStripe(secret, ts, body)
	if err := Verify("stripe", "whsec_"+secret, stripeSig, "", body, 300); err != nil {
		t.Fatalf("stripe: expected nil, got %v", err)
	}

	// GitHub
	ghSig := signGitHub(secret, body)
	if err := Verify("github", secret, ghSig, "", body, 0); err != nil {
		t.Fatalf("github: expected nil, got %v", err)
	}

	// Slack
	slackSig := signSlack(secret, ts, body)
	if err := Verify("slack", secret, slackSig, fmt.Sprintf("%d", ts), body, 300); err != nil {
		t.Fatalf("slack: expected nil, got %v", err)
	}

	// Custom
	customSig := signGitHub(secret, body)
	if err := Verify("custom", secret, customSig, "", body, 0); err != nil {
		t.Fatalf("custom: expected nil, got %v", err)
	}

	// Unknown
	if err := Verify("unknown", secret, "", "", body, 0); err == nil {
		t.Fatal("expected error for unknown provider, got nil")
	}
}

func TestVerifyWithRotation_CurrentSecretWorks(t *testing.T) {
	secret := "current_secret"
	body := []byte(`{"event":"test"}`)
	ts := time.Now().Unix()
	sig := signStripe(secret, ts, body)

	err := VerifyWithRotation("stripe", "whsec_"+secret, "", sig, "", body, 300, 24*time.Hour, nil)
	if err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestVerifyWithRotation_PreviousSecretWithinGrace(t *testing.T) {
	oldSecret := "old_secret"
	body := []byte(`{"event":"test"}`)
	ts := time.Now().Unix()
	sig := signStripe(oldSecret, ts, body)
	rotatedAt := time.Now().Add(-1 * time.Hour)

	err := VerifyWithRotation("stripe", "whsec_new_secret", "whsec_"+oldSecret, sig, "", body, 300, 24*time.Hour, &rotatedAt)
	if err != nil {
		t.Fatalf("expected nil with previous secret, got %v", err)
	}
}

func TestVerifyWithRotation_PreviousSecretOutsideGrace(t *testing.T) {
	oldSecret := "old_secret"
	body := []byte(`{"event":"test"}`)
	ts := time.Now().Unix()
	sig := signStripe(oldSecret, ts, body)
	rotatedAt := time.Now().Add(-48 * time.Hour)

	err := VerifyWithRotation("stripe", "whsec_new_secret", "whsec_"+oldSecret, sig, "", body, 300, 24*time.Hour, &rotatedAt)
	if err == nil {
		t.Fatal("expected error for secret outside grace period, got nil")
	}
}

func TestVerifyWithRotation_BothSecretsFail(t *testing.T) {
	body := []byte(`{"event":"test"}`)
	ts := time.Now().Unix()
	sig := signStripe("correct_secret", ts, body)
	rotatedAt := time.Now().Add(-1 * time.Hour)

	err := VerifyWithRotation("stripe", "whsec_wrong1", "whsec_wrong2", sig, "", body, 300, 24*time.Hour, &rotatedAt)
	if err == nil {
		t.Fatal("expected error when both secrets fail, got nil")
	}
}

func TestVerifyWithRotation_NoPreviousSecret(t *testing.T) {
	secret := "current_secret"
	body := []byte(`{"event":"test"}`)
	ts := time.Now().Unix()
	sig := signStripe("wrong_secret", ts, body)

	err := VerifyWithRotation("stripe", "whsec_"+secret, "", sig, "", body, 300, 24*time.Hour, nil)
	if err == nil {
		t.Fatal("expected error when current fails and no previous, got nil")
	}
}
