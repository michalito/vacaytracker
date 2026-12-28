// Command server runs the VacayTracker API, configured with environment variables.
//
//	server                          runs the API
//	server migrate                  only brings the database to the current version
//	server backup <file>            writes a copy of the database, also while the API is running
//	server reset-password <email>   gives a user a random password and prints it
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"vacaytracker-api/internal/config"
	"vacaytracker-api/internal/repository/sqlite"
	"vacaytracker-api/internal/server"
	"vacaytracker-api/internal/service"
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
	case len(args) == 1 && args[0] == "migrate":
		db, err := openDatabase(config.Load().DBPath)
		if err != nil {
			return err
		}
		return db.Close()
	case len(args) == 2 && args[0] == "backup":
		return sqlite.Backup(ctx, config.Load().DBPath, args[1])
	case len(args) == 2 && args[0] == "reset-password":
		return resetPassword(ctx, config.Load(), args[1])
	default:
		return errors.New("usage: server [migrate | backup <file> | reset-password <email>]")
	}
}

func resetPassword(ctx context.Context, cfg *config.Config, email string) error {
	db, err := openDatabase(cfg.DBPath)
	if err != nil {
		return err
	}
	auth := service.NewAuthService(sqlite.NewUserRepository(db), cfg.JWTSecret)
	password, err := auth.ResetPassword(ctx, email)
	if err := errors.Join(err, db.Close()); err != nil {
		return err
	}
	fmt.Println("New password:", password)
	return nil
}

func serve(ctx context.Context, cfg *config.Config) error {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	db, err := openDatabase(cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Printf("Failed to close the database: %v", err)
		}
	}()

	app, err := server.New(ctx, cfg, db)
	if err != nil {
		return err
	}
	return app.Run(ctx)
}

// openDatabase opens the database and brings it to the current version
func openDatabase(path string) (*sqlite.DB, error) {
	db, err := sqlite.New(path)
	if err != nil {
		return nil, err
	}
	if err := db.RunMigrations(time.Now()); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}
