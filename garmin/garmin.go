// Package garmin exposes the shared Garmin MCP tools and headless authentication.
// Hosts own identity, transport and encrypted session storage. No environment is read.
package garmin

import (
	"context"
	"io"

	internal "github.com/ArthurSens/fitness-mcp/internal/garmin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Service = internal.Service
type Backend = internal.Backend
type SessionStore = internal.SessionStore
type Error = internal.Error

func Register(server *mcp.Server, service *Service, observers ...func(*mcp.Tool)) error {
	return internal.Register(server, service, observers...)
}
func Login(ctx context.Context, email, password string, store SessionStore) (string, error) {
	return internal.Login(ctx, email, password, store)
}
func Lock(ctx context.Context, dir string) (func(), error) { return internal.Lock(ctx, dir) }
func SafeError(err error) *Error                           { return internal.SafeError(err) }

func ImportSession(ctx context.Context, dataDir, tokenFile string, input io.Reader) error {
	return internal.ImportSession(ctx, dataDir, tokenFile, input)
}
func OpenBackend(ctx context.Context, tokenFile string) (Backend, error) {
	return internal.OpenBackend(ctx, tokenFile)
}
