// Command beeproject is the BeeProject server: the API, the sign-in and the web frontend in
// one binary. It is configured through the environment (see .env.example and docs/api.md).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/api"
	"github.com/hobbyquaker/BeeProject/internal/auth"
	"github.com/hobbyquaker/BeeProject/internal/config"
	"github.com/hobbyquaker/BeeProject/internal/db"
	"github.com/hobbyquaker/BeeProject/internal/events"
	"github.com/hobbyquaker/BeeProject/internal/licenses"
	"github.com/hobbyquaker/BeeProject/internal/mail"
	"github.com/hobbyquaker/BeeProject/internal/store"
	"github.com/hobbyquaker/BeeProject/web"
)

// version is set by the build: -ldflags "-X main.version=…".
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "seed" {
		if err := runSeed(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "beeproject seed:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "test-mail" {
		if err := testMail(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "beeproject test-mail:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := healthcheck(); err != nil {
			fmt.Fprintln(os.Stderr, "beeproject healthcheck:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "licenses" {
		if _, err := os.Stdout.WriteString(licenses.Text); err != nil {
			os.Exit(1) // for example a pager that was closed
		}
		return
	}
	showVersion := flag.Bool("version", false, "print the version and exit")
	debug := flag.Bool("debug", false, "log at debug level")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "BeeProject %s\n\nUsage: beeproject [--version] [--debug]\n"+
			"       beeproject seed [--large] [--force]   fill an empty instance with demo data (development)\n"+
			"       beeproject test-mail <address>        send a test message through the mail server of BEE_SMTP_*\n"+
			"       beeproject licenses                   print the licence and the third-party notices\n"+
			"       beeproject healthcheck                ask the running server on BEE_LISTEN for /healthz (containers)\n\n"+
			"Configuration comes from the environment (BEE_LISTEN, BEE_DATA_DIR, BEE_BASE_URL,\n"+
			"BEE_OIDC_ISSUER, BEE_OIDC_CLIENT_ID, BEE_OIDC_CLIENT_SECRET, …); see .env.example.\n\n", version)
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("beeproject", version)
		return
	}

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(log)

	if err := run(log); err != nil {
		log.Error("beeproject stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Version = version
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := os.MkdirAll(cfg.UploadDir(), 0o750); err != nil {
		return fmt.Errorf("data directory: %w", err)
	}
	database, err := db.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer database.Close()

	hub := events.NewHub()
	st := store.New(database, hub)
	// Tasks with subtasks take their status from them; databases from before that are brought in line.
	if refs, err := st.AlignParents(ctx); err != nil {
		return fmt.Errorf("status of tasks with subtasks: %w", err)
	} else if len(refs) > 0 {
		log.Info("tasks with subtasks took over the status that follows from them", "count", len(refs), "tasks", refs)
	}
	authSvc := auth.New(cfg, st, log)
	if err := authSvc.EndDevSessions(ctx); err != nil {
		return err
	}
	frontend, embedded := web.FS()
	if !embedded {
		log.Warn("built without the web frontend; serving a placeholder page (use `make build` for the complete binary)")
	}
	app := api.New(cfg, st, hub, authSvc, log, frontend)
	defer app.Close() // before the database closes: the assistant writes what its turns left

	srv := &http.Server{
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// No WriteTimeout: the SSE stream stays open, and uploads and downloads may be slow.
	}
	// Open event streams would keep Shutdown waiting; closing the hub ends them.
	srv.RegisterOnShutdown(hub.Close)

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Listen, err)
	}
	app.Start(ctx)
	log.Info("beeproject is running", "version", version, "listen", ln.Addr().String(), "base_url", cfg.BaseURL,
		"data_dir", cfg.DataDir, "oidc", cfg.OIDCEnabled(), "dev_auth", cfg.DevAuth, "mail", cfg.MailEnabled())

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}
	stop() // a second signal kills the process the usual way
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		srv.Close()
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// testMail is `beeproject test-mail <address>`: one message through the configured mail server, with
// the server's answer on failure. It does not touch the database and works next to a running server.
func testMail(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: beeproject test-mail <address>")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if !cfg.MailEnabled() {
		return errors.New("BEE_SMTP_HOST is not set: no mail server is configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	if err := mail.SendProbe(ctx, cfg, args[0]); err != nil {
		return err
	}
	fmt.Printf("the mail server %s:%d took a test message for %s (sender %s)\n", cfg.SMTPHost, cfg.SMTPPort, args[0], cfg.SMTPFrom)
	return nil
}

// healthcheck asks the server on this machine's BEE_LISTEN for /healthz: the health check of the
// container image, which has no shell and no curl.
func healthcheck() error {
	listen := os.Getenv("BEE_LISTEN")
	if listen == "" {
		listen = ":8080"
	}
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return fmt.Errorf("BEE_LISTEN: %w", err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("/healthz answered %s", resp.Status)
	}
	return nil
}
