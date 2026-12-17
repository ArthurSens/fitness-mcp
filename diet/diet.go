// Package diet provides the existing local food diary and its MCP tools.
// Configuration and resource ownership are explicit; callers own the MCP server,
// transport, authentication, and telemetry.
package diet

import (
	"context"
	"errors"
	"fmt"
	"os"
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
	// if missing. Open requires a complete, compatible database.
	DBPath string
	// Timezone is a required name accepted by time.LoadLocation, for example
	// America/Sao_Paulo. Local retains the CLI's system-time-zone behavior.
	Timezone string
	// FoodsFile optionally imports an additional JSON catalog during
	// creation. Open ignores it: existing diaries read only their SQLite records.
	FoodsFile string
}

// Diary owns a food service and its SQLite connection. Obtain one with New,
// Create or Open and close it after its tools are no longer in use. Do not copy it.
type Diary struct {
	service *service.Service
}

// New is the local CLI convenience: Create if the destination is absent, Open
// otherwise. An existing file is never reseeded.
func New(ctx context.Context, cfg Config) (*Diary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(cfg.DBPath); errors.Is(err, os.ErrNotExist) {
		return Create(ctx, cfg)
	} else if err != nil {
		return nil, err
	}
	return Open(ctx, cfg)
}

// Create exclusively provisions a new private diary with its own copy of the
// bundled TACO and USDA catalogs. It refuses any existing destination. Schema, reference data and
// completion metadata commit atomically. A failed provisioning may leave an
// incomplete file; Open rejects it and Create never overwrites it.
func Create(ctx context.Context, cfg Config) (*Diary, error) {
	loc, err := privateConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	seed, err := catalog.InitialSeed(cfg.FoodsFile)
	if err != nil {
		return nil, err
	}
	db, err := store.CreatePrivate(ctx, cfg.DBPath, seed)
	if err != nil {
		return nil, err
	}
	return privateDiary(db, loc), nil
}

// Open opens only an existing, completely provisioned private diary. It never
// creates a missing file or seeds foods.
func Open(ctx context.Context, cfg Config) (*Diary, error) {
	loc, err := privateConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	db, err := store.OpenPrivate(ctx, cfg.DBPath)
	if err != nil {
		return nil, err
	}
	return privateDiary(db, loc), nil
}

func privateConfig(ctx context.Context, cfg Config) (*time.Location, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cfg.Timezone == "" {
		return nil, fmt.Errorf("informe um fuso IANA explícito")
	}
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return nil, fmt.Errorf("fuso IANA inválido")
	}
	return loc, nil
}

func privateDiary(db *store.Store, loc *time.Location) *Diary {
	return &Diary{service: &service.Service{Store: db, Location: loc}}
}

// RegisterTools binds the 15 existing diet_ tools to this diary. It does not
// register Garmin, connection_status, middleware, or a transport. Register once
// per server, before serving requests. The caller must keep the diary open.
// Optional observers receive definitions and scope metadata during registration;
// they must not mutate definitions.
func (d *Diary) RegisterTools(server *mcp.Server, observers ...func(*mcp.Tool)) {
	tools.Register(server, d.service, observers...)
}

// Ping checks the diary's SQLite connection.
func (d *Diary) Ping(ctx context.Context) error { return d.service.Store.Ping(ctx) }

// Close releases the diary's SQLite connection.
func (d *Diary) Close() error { return d.service.Store.Close() }

// Timezone returns the configured time zone used for inclusive date ranges.
func (d *Diary) Timezone() string { return d.service.Location.String() }

// FoodCount returns the number of foods stored in this diary.
func (d *Diary) FoodCount(ctx context.Context) (int, error) {
	c, err := d.service.FoodCatalog(ctx)
	if err != nil {
		return 0, err
	}
	return c.Count(), nil
}
