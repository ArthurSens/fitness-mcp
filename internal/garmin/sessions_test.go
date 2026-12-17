package garmin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gc "github.com/barnes-c/go-garminconnect/garminconnect"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type memorySession struct {
	raw   []byte
	saves int
	fail  bool
}

func (s *memorySession) Load() ([]byte, error) { return s.raw, nil }
func (s *memorySession) Save(raw []byte) error {
	if s.fail {
		return errors.New("private disk error")
	}
	s.raw = append([]byte(nil), raw...)
	s.saves++
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestHeadlessLoginMFAAndErrorsNeverReplaceSession(t *testing.T) {
	for _, tc := range []struct {
		body, code string
		status     int
	}{
		{`{"responseStatus":{"type":"MFA_REQUIRED"}}`, "mfa_unsupported", 200},
		{`{"responseStatus":{"type":"CAPTCHA_REQUIRED"}}`, "captcha_required", 200},
		{`PRIVATE password token`, "needs_login", 401},
		{`PRIVATE password token`, "rate_limited", 429},
	} {
		t.Run(tc.code, func(t *testing.T) {
			store := &memorySession{raw: []byte("existing")}
			c := gc.NewClient("", gc.WithHTTPClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "sso.garmin.com" {
					t.Fatalf("unexpected request: %s", r.URL.Host)
				}
				return response(tc.status, tc.body), nil
			})}))
			_, err := loginClient(context.Background(), c, "synthetic@example.test", "synthetic-password", store)
			if err == nil || SafeError(err).Code != tc.code || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatalf("unsafe error: %v", err)
			}
			if store.saves != 0 || string(store.raw) != "existing" {
				t.Fatal("failed login replaced prior session")
			}
			if tc.code == "mfa_unsupported" && !strings.Contains(err.Error(), "MyFitness") {
				t.Fatal("missing support instruction")
			}
		})
	}
}
func TestHeadlessLoginPersistsOnlyTokenAfterVerifiedProfile(t *testing.T) {
	store := &memorySession{}
	c := gc.NewClient("", gc.WithHTTPClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host {
		case "sso.garmin.com":
			return response(200, `{"serviceTicketId":"synthetic-ticket","serviceURL":"synthetic-service"}`), nil
		case "diauth.garmin.com":
			return response(200, `{"access_token":"synthetic-access","refresh_token":"synthetic-refresh","expires_in":3600}`), nil
		case "connectapi.garmin.com":
			return response(200, `{"displayName":"synthetic-identity"}`), nil
		default:
			t.Fatal("unexpected network destination")
			return nil, errors.New("unexpected")
		}
	})}))
	id, err := loginClient(context.Background(), c, "synthetic@example.test", "do-not-persist", store)
	if err != nil || id != "synthetic-identity" {
		t.Fatalf("login: %s %v", id, err)
	}
	if store.saves != 1 || strings.Contains(string(store.raw), "do-not-persist") || strings.Contains(string(store.raw), "@example") {
		t.Fatal("credentials persisted")
	}
	if !strings.Contains(string(store.raw), "synthetic-refresh") {
		t.Fatal("missing refresh token")
	}
}
func TestResumeRotatesWithoutSSOAndSavesEvenOnProfileFailure(t *testing.T) {
	for _, profileStatus := range []int{200, 503} {
		t.Run(fmt.Sprint(profileStatus), func(t *testing.T) {
			store := &memorySession{raw: []byte(`{"access_token":"old","refresh_token":"old-refresh","client_id":"synthetic","expires_at":"2000-01-01T00:00:00Z"}`)}
			calls := 0
			c := gc.NewClient("", gc.WithTokenJSON(store.raw), gc.WithHTTPClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host == "sso.garmin.com" {
					t.Fatal("resume attempted SSO")
				}
				if r.URL.Host == "diauth.garmin.com" {
					return response(200, `{"access_token":"new","refresh_token":"new-refresh","expires_in":3600}`), nil
				}
				calls++
				if calls == 1 {
					return response(401, ""), nil
				}
				return response(profileStatus, `{"displayName":"synthetic-identity"}`), nil
			})}))
			b, err := resumeClient(context.Background(), c, store)
			if (err == nil) != (profileStatus == 200) {
				t.Fatalf("resume: %v", err)
			}
			if store.saves != 1 || !strings.Contains(string(store.raw), "new-refresh") {
				t.Fatal("rotation was lost")
			}
			if err == nil && b.(*liveBackend).DisplayName() != "synthetic-identity" {
				t.Fatal("profile identity missing")
			}
		})
	}
}
func TestStoredSessionJournalSeparatesGarminIdentities(t *testing.T) {
	writes := 0
	s := testService(t, func(w http.ResponseWriter, r *http.Request) { writes++; _, _ = fmt.Fprint(w, `{"workoutId":123}`) })
	s.Sessions = &memorySession{}
	args := `{"idempotency_key":"shared","workout":{"workoutName":"synthetic","sportType":{"sportTypeKey":"running"},"workoutSegments":[{"workoutSteps":[{"stepOrder":1}]}]}}`
	for _, id := range []string{"identity-a", "identity-b", "identity-a"} {
		original := s.Open
		// Open returns the same test backend; only identity changes between connections.
		b, err := original(context.Background(), "")
		if err != nil {
			t.Fatal(err)
		}
		gc.WithDisplayName(id)(b.(*liveBackend).Client)
		if _, err = execute(s, "create_workout", args); err != nil {
			t.Fatal(err)
		}
	}
	if writes != 2 {
		t.Fatalf("expected separate write and replay, got %d", writes)
	}
	files, err := filepath.Glob(filepath.Join(s.DataDir, "operations", "*", "operations.sqlite"))
	if err != nil || len(files) != 2 {
		t.Fatal("journals not namespaced")
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "workoutName") {
			t.Fatal("journal retained workout payload")
		}
	}
}
func TestRegisteredGarminScopeMetadata(t *testing.T) {
	observed := 0
	// Every definition shares its scope with hosts, including future additions.
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	if err := Register(server, &Service{}, func(tool *mcp.Tool) {
		observed++
		scope, _ := tool.Meta["fitness.required_scope"].(string)
		if scope != "garmin:read" && scope != "garmin:write" {
			t.Fatalf("missing scope: %s", tool.Name)
		}
		if (scope == "garmin:read") != tool.Annotations.ReadOnlyHint {
			t.Fatal("incorrect scope")
		}
	}); err != nil {
		t.Fatal(err)
	}
	if observed == 0 {
		t.Fatal("no tools registered")
	}
}

func TestResumeFailurePreservesTokensAndNeverAttemptsSSO(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		status     int
		network    bool
	}{
		{name: "revoked", code: "needs_login", status: 400},
		{name: "rate-limit", code: "rate_limited", status: 429},
		{name: "server-outage", code: "garmin_unavailable", status: 503},
		{name: "network-outage", code: "garmin_unavailable", network: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := []byte(`{"access_token":"old","refresh_token":"old-refresh","client_id":"synthetic","expires_at":"2000-01-01T00:00:00Z"}`)
			store := &memorySession{raw: original}
			c := gc.NewClient("", gc.WithTokenJSON(original), gc.WithHTTPClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				switch r.URL.Host {
				case "connectapi.garmin.com":
					return response(401, ""), nil
				case "diauth.garmin.com":
					if tc.network {
						return nil, &net.DNSError{Err: "synthetic", Name: "synthetic.example", IsTemporary: true}
					}
					return response(tc.status, "PRIVATE upstream diagnostic"), nil
				default:
					t.Fatalf("unexpected SSO request: %s", r.URL.Host)
					return nil, errors.New("unexpected request")
				}
			})}))
			_, err := resumeClient(context.Background(), c, store)
			if err == nil || SafeError(err).Code != tc.code {
				t.Fatalf("incorrect failure classification: %v", err)
			}
			if strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("upstream body leaked")
			}
			if !strings.Contains(string(store.raw), "old-refresh") {
				t.Fatal("refresh failure discarded session")
			}
		})
	}
}
