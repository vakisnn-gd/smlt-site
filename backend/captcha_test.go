package main

import (
	"testing"
	"time"
)

func TestCaptchaAnswerChecksExistenceAndExpiryAtomically(t *testing.T) {
	mu.Lock()
	oldCaptchas := captchas
	captchas = map[string]*Captcha{
		"active":  {ID: "active", Answer: "READY", CreatedAt: time.Now()},
		"expired": {ID: "expired", Answer: "STALE", CreatedAt: time.Now().Add(-captchaTTL - time.Second)},
	}
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		captchas = oldCaptchas
		mu.Unlock()
	})

	if answer, ok := captchaAnswer("active"); !ok || answer != "READY" {
		t.Fatalf("captchaAnswer(active) = %q, %v; want READY, true", answer, ok)
	}
	if answer, ok := captchaAnswer("expired"); ok || answer != "" {
		t.Fatalf("captchaAnswer(expired) = %q, %v; want empty, false", answer, ok)
	}
	if answer, ok := captchaAnswer("missing"); ok || answer != "" {
		t.Fatalf("captchaAnswer(missing) = %q, %v; want empty, false", answer, ok)
	}
}
