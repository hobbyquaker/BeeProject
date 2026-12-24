package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/hobbyquaker/BeeProject/internal/config"
	"github.com/hobbyquaker/BeeProject/internal/seed"
)

// runSeed is `beeproject seed`: demo data for development, tests and screenshots (internal/seed).
func runSeed(args []string) error {
	fs := flag.NewFlagSet("beeproject seed", flag.ContinueOnError)
	force := fs.Bool("force", false, "seed although the database already has projects")
	large := fs.Bool("large", false, "add a large project for performance checks")
	tasks := fs.Int("tasks", 400, "with --large: how many tasks and subtasks the large project gets")
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), "Usage: beeproject seed [--large [--tasks N]] [--force]\n\n"+
			"Fills the instance in BEE_DATA_DIR with demo data: three projects (a bathroom renovation, a garden,\n"+
			"a wedding), wiki pages and the users olga@, jonas@ and pia@example.org, who sign in through the dev\n"+
			"login (BEE_DEV_AUTH=true). Refuses to run when the database already has projects. Stop the server first.\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	// The seed signs nobody in, so it does not need the sign-in to be configured.
	cfg, err := config.FromEnv(func(key string) string {
		if key == "BEE_DEV_AUTH" {
			return "true"
		}
		return os.Getenv(key)
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.UploadDir(), 0o750); err != nil {
		return fmt.Errorf("data directory: %w", err)
	}
	opts := seed.Options{Force: *force}
	if *large {
		if *tasks < 1 || *tasks > 20000 {
			return fmt.Errorf("--tasks must be 1 to 20000")
		}
		opts.LargeTasks = *tasks
	}
	// The requests of the seed are not worth a log line each; problems are.
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	res, err := seed.Run(context.Background(), cfg, log, opts)
	if err != nil {
		return err
	}
	fmt.Printf("seeded %s: %d users, %d projects, %d tasks, %d wiki pages\n", cfg.DataDir, res.Users, res.Projects, res.Tasks, res.WikiPages)
	fmt.Println("sign in through the dev login (BEE_DEV_AUTH=true) as olga@example.org, jonas@example.org or pia@example.org")
	return nil
}
