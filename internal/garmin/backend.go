package garmin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	gc "github.com/barnes-c/go-garminconnect/garminconnect"
	"golang.org/x/sys/unix"
)

// Backend preserves native Garmin read payloads and delegates authentication and
// writes to Barnes. Paths are selected internally, never supplied by MCP callers.
type Backend interface {
	Read(context.Context, string, url.Values) (json.RawMessage, error)
	CreateWorkout(context.Context, any) (map[string]json.RawMessage, error)
	ScheduleWorkout(context.Context, int64, time.Time) (*gc.ScheduledWorkout, error)
	DeleteWorkout(context.Context, int64) error
	UnscheduleWorkout(context.Context, int64) error
	AddWeighIn(context.Context, float64, string, time.Time) error
	DeleteWeighIn(context.Context, time.Time, int64) error
	UploadActivity(context.Context, []byte, string) (*gc.UploadResult, error)
}

type liveBackend struct {
	*gc.Client
	tokenFile string
	http      *http.Client
	baseURL   string
	sessions  SessionStore
}

func HTTPClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func OpenBackend(ctx context.Context, tokenFile string) (Backend, error) {
	if _, err := os.Stat(tokenFile); err != nil {
		return nil, failure("needs_login", "Execute fitness-mcp garmin login localmente.")
	}
	c := gc.NewClient(tokenFile)
	if err := c.Login(ctx, "", ""); err != nil {
		return nil, err
	}
	return &liveBackend{Client: c, tokenFile: tokenFile, http: HTTPClient(), baseURL: "https://connectapi.garmin.com"}, nil
}

func (b *liveBackend) Read(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	path = strings.ReplaceAll(path, "@user", url.PathEscape(b.DisplayName()))
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.baseURL+path+"?"+query.Encode(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+b.Token())
		req.Header.Set("Accept", "application/json")
		resp, err := b.http.Do(req)
		if err != nil {
			return nil, err
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024+1))
		_ = resp.Body.Close()
		if resp.StatusCode == 401 && attempt == 0 {
			if b.sessions != nil {
				// Barnes refreshes on a profile 401; this path never submits
				// an empty-password SSO login. Preserve rotation on errors.
				_, err := b.UserProfile(ctx)
				if saveErr := b.persist(); saveErr != nil {
					return nil, saveErr
				}
				if err != nil {
					return nil, err
				}
			} else {
				// Ask Barnes to rotate the DI refresh token; never implement the OAuth flow here.
				token, err := b.TokenJSON()
				if err != nil {
					return nil, err
				}
				var expired map[string]any
				if json.Unmarshal(token, &expired) != nil {
					return nil, failure("needs_login", "Sessão Garmin inválida.")
				}
				expired["expires_at"] = time.Unix(0, 0).UTC().Format(time.RFC3339)
				token, _ = json.Marshal(expired)
				refreshed := gc.NewClient(b.tokenFile, gc.WithTokenJSON(token))
				err = refreshed.Login(ctx, "", "")
				b.Client = refreshed
				if saveErr := b.persist(); saveErr != nil {
					return nil, saveErr
				}
				if err != nil {
					return nil, err
				}
			}
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, &httpError{resp.StatusCode}
		}
		if resp.StatusCode == http.StatusNoContent {
			return json.RawMessage(`null`), nil
		}
		if readErr != nil {
			return nil, readErr
		}
		if len(data) > 16*1024*1024 || !json.Valid(data) {
			return nil, failure("unexpected_response", "Resposta Garmin inválida ou grande demais.")
		}
		return json.RawMessage(data), nil
	}
	return nil, failure("needs_login", "Execute fitness-mcp garmin login localmente.")
}

// Lock serializes token rotation and mutation journals across local processes.
func Lock(ctx context.Context, dataDir string) (func(), error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dataDir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			return func() { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN); _ = f.Close() }, nil
		}
		if !errors.Is(err, unix.EWOULDBLOCK) {
			_ = f.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
}

type httpError struct{ status int }

func (e *httpError) Error() string { return fmt.Sprintf("Garmin HTTP %d", e.status) }
