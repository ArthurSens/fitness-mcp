package garmin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gc "github.com/barnes-c/go-garminconnect/garminconnect"
)

func TestImportPythonSessionIsOfflinePrivateAndCompatibleWithBarnes(t *testing.T) {
	jwt := "fixture." + base64.RawURLEncoding.EncodeToString([]byte(`{"exp":1893456000}`)) + ".fixture"
	raw, _ := json.Marshal(map[string]string{"di_token": jwt, "di_refresh_token": "fixture-refresh", "di_client_id": "fixture-client"})
	root := t.TempDir()
	target := filepath.Join(root, "session", "tokens.json")
	if err := ImportSession(context.Background(), root, target, strings.NewReader(string(raw))); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	var got sessionToken
	if err = json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.AccessToken != jwt || got.RefreshToken != "fixture-refresh" || got.ClientID != "fixture-client" || !got.ExpiresAt.Equal(time.Unix(1893455940, 0)) {
		t.Fatal("conversion did not preserve credentials and expiry")
	}
	client := gc.NewClient("", gc.WithTokenJSON(data))
	if client.Token() != jwt {
		t.Fatal("Barnes could not parse imported session")
	}
	info, _ := os.Stat(target)
	if info.Mode().Perm() != 0600 {
		t.Fatalf("mode %o", info.Mode().Perm())
	}
	if err = ImportSession(context.Background(), root, target, strings.NewReader(string(raw))); err == nil {
		t.Fatal("overwrote existing session")
	}
	unchanged, _ := os.ReadFile(target)
	if string(unchanged) != string(data) {
		t.Fatal("existing session changed")
	}
}

func TestImportRejectsBadOrAmbiguousInputWithoutEchoingSecrets(t *testing.T) {
	for _, raw := range []string{`{`, `null`, `{ "di_token":"SECRET" }`, `{"di_token":"SECRET","access_token":"OTHER"}`, strings.Repeat("SECRET", 12000)} {
		root := t.TempDir()
		target := filepath.Join(root, "tokens.json")
		err := ImportSession(context.Background(), root, target, strings.NewReader(raw))
		if err == nil {
			t.Fatal("accepted invalid input")
		}
		if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "OTHER") {
			t.Fatal("input leaked")
		}
		if _, e := os.Stat(target); !os.IsNotExist(e) {
			t.Fatal("invalid input wrote session")
		}
	}
}

func TestConvertBarnesSessionPreservesRefreshExpiryAndUsesEarlierAccessExpiry(t *testing.T) {
	expiry := time.Unix(1893455940, 0).UTC()
	refreshExpiry := expiry.Add(24 * time.Hour)
	jwt := "fixture." + base64.RawURLEncoding.EncodeToString([]byte(`{"exp":1893456000}`)) + ".fixture"
	for _, explicit := range []time.Time{expiry.Add(-time.Hour), expiry.Add(time.Hour)} {
		original := sessionToken{
			AccessToken: jwt, RefreshToken: "fixture-refresh", ClientID: "fixture-client",
			ExpiresAt: explicit, RefreshExpiresAt: refreshExpiry,
		}
		raw, _ := json.Marshal(original)
		got, err := convertSession(raw)
		if err != nil {
			t.Fatal(err)
		}
		want := expiry
		if explicit.Before(want) {
			want = explicit
		}
		if got.AccessToken != jwt || got.RefreshToken != original.RefreshToken || got.ClientID != original.ClientID || !got.ExpiresAt.Equal(want) || !got.RefreshExpiresAt.Equal(refreshExpiry) {
			t.Fatal("Barnes conversion lost credentials or token expiration")
		}
	}
}
