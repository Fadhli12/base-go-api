package service

import (
	"time"

	"github.com/example/go-api-base/internal/webhook/sigverify"
)

// VerifyInboundSignature delegates to the sigverify leaf package.
// This wrapper maintains backward compatibility with existing callers.
func VerifyInboundSignature(provider, secret, sigHeader, timestampHeader string, body []byte, toleranceSeconds int64) error {
	return sigverify.Verify(provider, secret, sigHeader, timestampHeader, body, toleranceSeconds)
}

// VerifyWithRotation delegates to the sigverify leaf package.
func VerifyWithRotation(provider, secret, previousSecret, sigHeader, timestampHeader string, body []byte, toleranceSeconds int64, gracePeriod time.Duration, secretRotatedAt *time.Time) error {
	return sigverify.VerifyWithRotation(provider, secret, previousSecret, sigHeader, timestampHeader, body, toleranceSeconds, gracePeriod, secretRotatedAt)
}
