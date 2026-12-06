package garmin

import (
	"encoding/json"
	"strings"
	"testing"

	gc "github.com/barnes-c/go-garminconnect/garminconnect"
)

func TestRateLimitDiagnosticUsesOnlyAllowlistedStage(t *testing.T) {
	for _, path := range []string{"https://sso.garmin.com/mobile/api/login", "https://example.com/SECRET"} {
		safe := SafeError(&gc.APIError{StatusCode: 429, Path: path, Body: "PRIVATE credentials"})
		encoded, _ := json.Marshal(safe)
		if safe.Code != "rate_limited" || strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "PRIVATE") {
			t.Fatalf("unsafe diagnostic: %s", encoded)
		}
		if strings.Contains(path, "sso.garmin.com") && !strings.Contains(safe.Message, "SSO mobile") {
			t.Fatal("missing login stage")
		}
	}
}
