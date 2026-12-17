package garmin

import (
	"context"

	gc "github.com/barnes-c/go-garminconnect/garminconnect"
)

// SessionStore persists a Barnes token envelope. Implementations must isolate users,
// write atomically and protect secrets at rest. No password is passed to the store.
// The caller serializes login, refresh, disconnect and Execute with Lock.
type SessionStore interface {
	Load() ([]byte, error)
	Save([]byte) error
}

// Login authenticates without MFA or disk token caching. A failed attempt never
// replaces an existing session. The returned identity namespaces mutation journals.
func Login(ctx context.Context, email, password string, store SessionStore) (string, error) {
	c := gc.NewClient("")
	return loginClient(ctx, c, email, password, store)
}

func loginClient(ctx context.Context, c *gc.Client, email, password string, store SessionStore) (string, error) {
	if err := c.Login(ctx, email, password); err != nil {
		return "", SafeError(err)
	}
	if c.DisplayName() == "" {
		return "", failure("unexpected_response", "Identidade Garmin ausente.")
	}
	raw, err := c.TokenJSON()
	if err != nil {
		return "", SafeError(err)
	}
	if err = store.Save(raw); err != nil {
		return "", failure("session_unavailable", "Não foi possível salvar a sessão Garmin.")
	}
	return c.DisplayName(), nil
}

func openStoredBackend(ctx context.Context, store SessionStore) (Backend, error) {
	raw, err := store.Load()
	if err != nil {
		return nil, failure("needs_login", "Conecte ou reconecte o Garmin na página da sua conta.")
	}
	c := gc.NewClient("", gc.WithTokenJSON(raw))
	return resumeClient(ctx, c, store)
}

func resumeClient(ctx context.Context, c *gc.Client, store SessionStore) (Backend, error) {
	b := &liveBackend{Client: c, sessions: store, http: HTTPClient(), baseURL: "https://connectapi.garmin.com"}
	// A profile read uses Barnes' refresh-on-401 without falling back to SSO
	// with empty credentials when a refresh is rejected or unavailable.
	profile, err := c.UserProfile(ctx)
	// Preserve rotated refresh tokens even when fetching the profile fails.
	if saveErr := b.persist(); saveErr != nil {
		return nil, saveErr
	}
	if err != nil {
		return nil, SafeError(err)
	}
	if profile == nil || profile.DisplayName == "" {
		return nil, failure("unexpected_response", "Identidade Garmin ausente.")
	}
	gc.WithDisplayName(profile.DisplayName)(c)
	return b, nil
}

func (b *liveBackend) persist() error {
	if b.sessions == nil {
		return nil
	}
	raw, err := b.TokenJSON()
	if err == nil {
		err = b.sessions.Save(raw)
	}
	if err != nil {
		return failure("session_unavailable", "Não foi possível salvar a sessão Garmin.")
	}
	return nil
}
