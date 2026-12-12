package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
	"github.com/ArthurSens/fitness-mcp/internal/diet/service"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
	"github.com/ArthurSens/fitness-mcp/internal/garmin"
	"github.com/ArthurSens/fitness-mcp/internal/mcpserver"
	"github.com/ArthurSens/fitness-mcp/internal/telemetry"
	gc "github.com/barnes-c/go-garminconnect/garminconnect"
	"github.com/joho/godotenv"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/term"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
func run() error {
	flags := flag.NewFlagSet("fitness-mcp", flag.ContinueOnError)
	envFile := flags.String("env-file", "", "arquivo .env opcional; ambiente tem prioridade")
	version := flags.Bool("version", false, "mostrar versão")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return err
	}
	if *version {
		fmt.Println(mcpserver.Version)
		return nil
	}
	if *envFile != "" {
		if err := godotenv.Load(*envFile); err != nil {
			return fmt.Errorf("não foi possível carregar arquivo de ambiente")
		}
	}
	root, err := os.UserConfigDir()
	if err != nil && os.Getenv("FITNESS_DATA_DIR") == "" {
		return fmt.Errorf("configure FITNESS_DATA_DIR")
	}
	root = env("FITNESS_DATA_DIR", filepath.Join(root, "fitness-mcp"))
	garminDir := filepath.Join(root, "garmin")
	tokens := env("GARMIN_TOKEN_FILE", filepath.Join(garminDir, "tokens.json"))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	args := flags.Args()
	if len(args) == 2 && args[0] == "garmin" && args[1] == "login" {
		return login(ctx, garminDir, tokens)
	}
	if len(args) == 3 && args[0] == "garmin" && args[1] == "import-session" && args[2] == "--stdin" {
		if err := garmin.ImportSession(ctx, garminDir, tokens, os.Stdin); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "Sessão importada localmente. Execute doctor --garmin para validar na API.")
		return nil
	}
	command := "serve"
	if len(args) > 0 {
		command = args[0]
	}
	checkGarmin := len(args) == 2 && args[0] == "doctor" && args[1] == "--garmin"
	if (len(args) > 1 && !checkGarmin) || (command != "serve" && command != "doctor") {
		return fmt.Errorf("uso: fitness-mcp [-env-file arquivo] [serve|doctor [--garmin]|garmin login|garmin import-session --stdin]")
	}
	loc, err := time.LoadLocation(env("FITNESS_TIMEZONE", "America/Sao_Paulo"))
	if err != nil {
		return fmt.Errorf("FITNESS_TIMEZONE inválido")
	}
	c, err := catalog.New(os.Getenv("DIET_FOODS_FILE"))
	if err != nil {
		return err
	}
	db, err := store.Open(env("DIET_DB_PATH", filepath.Join(root, "diet.sqlite")))
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	diet := &service.Service{Catalog: c, Store: db, Location: loc}
	g := &garmin.Service{DataDir: garminDir, TokenFile: tokens, Location: loc}
	if command == "doctor" {
		c, err = diet.FoodCatalog(ctx)
		if err != nil {
			return err
		}
		_, statErr := os.Stat(tokens)
		out := map[string]any{"version": mcpserver.Version, "diet_ready": db.Ping(ctx) == nil, "food_count": c.Count(), "timezone": loc.String(), "garmin_session_present": statErr == nil, "garmin_authentication_checked": checkGarmin}
		var checkErr error
		if checkGarmin {
			unlock, e := garmin.Lock(ctx, garminDir)
			if e != nil {
				return e
			}
			_, checkErr = garmin.OpenBackend(ctx, tokens)
			unlock()
			out["garmin_authenticated"] = checkErr == nil
			if checkErr != nil {
				out["garmin_error"] = garmin.SafeError(checkErr)
			}
		}
		if err = json.NewEncoder(os.Stdout).Encode(out); err != nil {
			return err
		}
		if checkErr != nil {
			return garmin.SafeError(checkErr)
		}
		return nil
	}
	shutdown, telemetryErr := telemetry.Start(ctx, mcpserver.Version)
	if telemetryErr != nil {
		fmt.Fprintln(os.Stderr, telemetryErr)
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), telemetry.ShutdownTimeout)
		defer cancel()
		if shutdown(flushCtx) != nil {
			fmt.Fprintln(os.Stderr, "telemetry: shutdown did not complete")
		}
	}()
	server, err := mcpserver.New(diet, g)
	if err != nil {
		return err
	}
	if err = server.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil && !strings.Contains(err.Error(), "EOF") {
		return err
	}
	return nil
}
func login(ctx context.Context, dataDir, tokenFile string) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return fmt.Errorf("login exige terminal interativo")
	}
	unlock, err := garmin.Lock(ctx, dataDir)
	if err != nil {
		return err
	}
	defer unlock()
	if err = os.MkdirAll(filepath.Dir(tokenFile), 0700); err != nil {
		return err
	}
	fmt.Fprint(os.Stderr, "Email Garmin: ")
	email, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return fmt.Errorf("não foi possível ler email")
	}
	prompt := func(label string) (string, error) {
		fmt.Fprint(os.Stderr, label)
		raw, e := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		return string(raw), e
	}
	password, err := prompt("Senha Garmin: ")
	if err != nil {
		return fmt.Errorf("não foi possível ler senha")
	}
	// Empty token path forces explicit login to use the supplied account.
	client := gc.NewClient("", gc.WithMFAPrompt(func() (string, error) { return prompt("Código MFA Garmin: ") }))
	if err = client.Login(ctx, strings.TrimSpace(email), password); err != nil {
		return garmin.SafeError(err)
	}
	raw, err := client.TokenJSON()
	if err != nil {
		return garmin.SafeError(err)
	}
	f, err := os.CreateTemp(filepath.Dir(tokenFile), ".login-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if _, err = f.Write(raw); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), tokenFile); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Sessão Garmin salva. Use doctor --garmin para verificar.")
	return nil
}
