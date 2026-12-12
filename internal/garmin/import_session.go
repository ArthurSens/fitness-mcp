package garmin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// sessionToken is the Barnes persistence format. Python's three DI fields map
// to the same credentials; importing does not make any network request.
type sessionToken struct {
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"refresh_token"`
	ClientID         string    `json:"client_id"`
	ExpiresAt        time.Time `json:"expires_at"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at,omitzero"`
}

func convertSession(raw []byte) (sessionToken, error) {
	invalid := func() (sessionToken, error) {
		return sessionToken{}, fmt.Errorf("sessão inválida; esperado JSON DI Python ou Barnes com access token, refresh token e client ID")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return invalid()
	}
	var out sessionToken
	if _, python := fields["di_token"]; python {
		for _, name := range []string{"access_token", "refresh_token", "client_id"} {
			if _, mixed := fields[name]; mixed {
				return invalid()
			}
		}
		var old struct {
			Access  string `json:"di_token"`
			Refresh string `json:"di_refresh_token"`
			Client  string `json:"di_client_id"`
		}
		if json.Unmarshal(raw, &old) != nil {
			return invalid()
		}
		out.AccessToken, out.RefreshToken, out.ClientID = old.Access, old.Refresh, old.Client
	} else if json.Unmarshal(raw, &out) != nil {
		return invalid()
	}
	for _, value := range []string{out.AccessToken, out.RefreshToken, out.ClientID} {
		if value == "" || strings.ContainsAny(value, " \t\r\n") {
			return invalid()
		}
	}
	if len(out.ClientID) > 256 {
		return invalid()
	}
	// The JWT expiry is scheduling metadata only. Authenticity is checked by
	// Garmin on use; no claim is used to grant permissions or select an account.
	parts := strings.Split(out.AccessToken, ".")
	if len(parts) == 3 {
		if payload, e := base64.RawURLEncoding.DecodeString(parts[1]); e == nil {
			var claims struct {
				Exp int64 `json:"exp"`
			}
			if json.Unmarshal(payload, &claims) == nil && claims.Exp > 0 && claims.Exp < 7258118400 {
				expiry := time.Unix(claims.Exp, 0).UTC().Add(-time.Minute)
				if out.ExpiresAt.IsZero() || expiry.Before(out.ExpiresAt) {
					out.ExpiresAt = expiry
				}
			}
		}
	}
	if out.ExpiresAt.IsZero() {
		return invalid()
	}
	return out, nil
}

// ImportSession requires an explicit local stdin operation. It never overwrites
// a session, emits tokens, logs in, or imports the old mutation journal.
func ImportSession(ctx context.Context, dataDir, tokenFile string, input io.Reader) error {
	raw, err := io.ReadAll(io.LimitReader(input, 64*1024+1))
	if err != nil || len(raw) > 64*1024 {
		return fmt.Errorf("não foi possível ler sessão; limite de 64 KiB")
	}
	token, err := convertSession(raw)
	if err != nil {
		return err
	}
	unlock, err := Lock(ctx, dataDir)
	if err != nil {
		return err
	}
	defer unlock()
	if _, err = os.Lstat(tokenFile); err == nil {
		return fmt.Errorf("já existe uma sessão no destino; importação recusada")
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("não foi possível verificar destino da sessão")
	}
	if err = os.MkdirAll(filepath.Dir(tokenFile), 0700); err != nil {
		return fmt.Errorf("não foi possível criar diretório da sessão")
	}
	encoded, err := json.Marshal(token)
	if err != nil {
		return fmt.Errorf("não foi possível serializar sessão")
	}
	f, err := os.CreateTemp(filepath.Dir(tokenFile), ".import-*")
	if err != nil {
		return fmt.Errorf("não foi possível preparar sessão")
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if _, err = f.Write(encoded); err != nil {
		_ = f.Close()
		return fmt.Errorf("não foi possível salvar sessão")
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("não foi possível persistir sessão")
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("não foi possível fechar sessão")
	}
	if err = os.Rename(f.Name(), tokenFile); err != nil {
		return fmt.Errorf("não foi possível finalizar importação")
	}
	return nil
}
