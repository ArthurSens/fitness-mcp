// Package diet provides the existing local food diary and its MCP tools.
// Configuration and resource ownership are explicit; callers own the MCP server,
// transport, authentication, and telemetry.
package diet

import (
	"context"
	"fmt"
	"time"
	_ "time/tzdata"

	tools "github.com/ArthurSens/fitness-mcp/internal/diet"
	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
	"github.com/ArthurSens/fitness-mcp/internal/diet/service"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Config supplies all configuration; no environment variables are read.
type Config struct {
	// DBPath is a persistent SQLite file. New creates it and its parent directory
	// if missing, and migrates supported existing databases, as the local CLI does.
	DBPath string
	// Timezone is a required name accepted by time.LoadLocation, for example
	// America/Sao_Paulo. Local retains the CLI's system-time-zone behavior.
	Timezone string
	// FoodsFile optionally adds the legacy JSON catalog to the bundled TACO foods.
	// Foods stored in SQLite are combined with this catalog on each operation.
	FoodsFile string
}

// Diary owns a food service and its SQLite connection. Obtain one with New and
// close it after its tools are no longer in use. Do not copy a Diary.
type Diary struct {
	service *service.Service
}

// New opens or creates a local diary, preserving the local CLI's catalog and
// storage behavior. It is not the strict existing-only Open or exclusive Create
// proposed for future account provisioning. It does not load a per-account TACO.
func New(ctx context.Context, cfg Config) (*Diary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cfg.Timezone == "" {
		return nil, fmt.Errorf("informe um fuso IANA")
	}
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return nil, fmt.Errorf("fuso IANA inválido")
	}
	c, err := catalog.New(cfg.FoodsFile)
	if err != nil {
		return nil, err
	}
	db, err := store.Open(cfg.DBPath)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Diary{service: &service.Service{Catalog: c, Store: db, Location: loc}}, nil
}

// RegisterTools binds the 13 existing diet_ tools to this diary. It does not
// register Garmin, connection_status, middleware, or a transport. Register once
// per server, before serving requests. The caller must keep the diary open.
func (d *Diary) RegisterTools(server *mcp.Server) {
	tools.Register(server, d.service)
}

// Ping checks the diary's SQLite connection.
func (d *Diary) Ping(ctx context.Context) error { return d.service.Store.Ping(ctx) }

// Close releases the diary's SQLite connection.
func (d *Diary) Close() error { return d.service.Store.Close() }

// Timezone returns the configured time zone used for inclusive date ranges.
func (d *Diary) Timezone() string { return d.service.Location.String() }

// FoodCount returns the number of foods in the current combined catalog.
func (d *Diary) FoodCount(ctx context.Context) (int, error) {
	c, err := d.service.FoodCatalog(ctx)
	if err != nil {
		return 0, err
	}
	return c.Count(), nil
}
