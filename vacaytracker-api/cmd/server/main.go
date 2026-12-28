// Command server runs the VacayTracker API, configured with environment variables.
//
//	server                 runs the API
//	server backup <file>   writes a copy of the database, also while the API is running
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"

	"vacaytracker-api/internal/config"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/server"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	// The first signal asks to finish, a second one ends the program at once
	context.AfterFunc(ctx, stop)

	if err := run(ctx, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string) error {
	switch {
	case len(args) == 0:
		return serve(ctx, config.Load())
	case len(args) == 2 && args[0] == "backup":
		return sqlite.Backup(ctx, config.Load().DBPath, args[1])
	default:
		return errors.New("usage: server [backup <file>]")
	}
}

func serve(ctx context.Context, cfg *config.Config) error {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	db, err := sqlite.New(cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Printf("Failed to close the database: %v", err)
		}
	}()

	if err := db.RunMigrations(); err != nil {
		return err
	}

	app, err := server.New(ctx, cfg, db)
	if err != nil {
		return err
	}
	return app.Run(ctx)
}
