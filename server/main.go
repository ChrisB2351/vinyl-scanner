package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"

	"github.com/joho/godotenv"
	"github.com/urfave/cli/v3"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	err := godotenv.Load()
	if os.IsNotExist(err) {
		log.Printf("no .env file found, skipping")
	} else if err != nil {
		log.Fatalf("failed loading .env file: %s", err)
	}

	app := &cli.Command{
		Name:  "vinyl-server",
		Usage: "Vinyl scanner server and storage.",
	}
	app.Flags = []cli.Flag{
		&cli.IntFlag{
			Name:    "port",
			Value:   8080,
			Usage:   "port to run server on",
			Sources: cli.EnvVars("VINYL_PORT"),
		},
		&cli.StringFlag{
			Name:     "telegram-token",
			Usage:    "telegram bot token",
			Sources:  cli.EnvVars("VINYL_TG_TOKEN"),
			Required: true,
		},
		&cli.Int64SliceFlag{
			Name:     "telegram-chat-id",
			Usage:    "telegram bot chat id or comma-separated ids",
			Sources:  cli.EnvVars("VINYL_TG_CHAT_ID"),
			Required: true,
		},
		&cli.StringFlag{
			Name:     "data-directory",
			Usage:    "data directory where the logs and the vinyl data is stored",
			Sources:  cli.EnvVars("VINYL_DATA_DIR"),
			Required: true,
		},
		&cli.StringFlag{
			Name:     "base-url",
			Usage:    "hostname and path to where the dashboard will be available at",
			Sources:  cli.EnvVars("VINYL_BASE_URL"),
			Required: true,
		},
		&cli.StringFlag{
			Name:    "api-token",
			Usage:   "api endpoint authentication token",
			Sources: cli.EnvVars("VINYL_API_TOKEN"),
		},
		&cli.StringFlag{
			Name:    "jwt-secret",
			Usage:   "jwt tokens secret",
			Sources: cli.EnvVars("VINYL_JWT_SECRET"),
		},
		&cli.StringFlag{
			Name:    "login-username",
			Usage:   "admin interface username",
			Sources: cli.EnvVars("VINYL_LOGIN_USERNAME"),
		},
		&cli.StringFlag{
			Name:    "login-password",
			Usage:   "admin interface base64 hashed password generated with 'password' subcommand",
			Sources: cli.EnvVars("VINYL_LOGIN_PASSWORD"),
		},
	}
	app.Action = func(_ context.Context, cmd *cli.Command) error {
		cfg := &config{
			tgToken:   cmd.String("telegram-token"),
			tgChatIDs: cmd.Int64Slice("telegram-chat-id"),
			apiToken:  cmd.String("api-token"),
			dataDir:   cmd.String("data-directory"),
			baseURL:   cmd.String("base-url"),
			jwtSecret: cmd.String("jwt-secret"),
			username:  cmd.String("login-username"),
			password:  cmd.String("login-password"),
		}

		handler, err := newServer(cfg)
		if err != nil {
			return err
		}

		// Start HTTP handler.
		quit := make(chan os.Signal, 2)
		var wg sync.WaitGroup
		wg.Add(1)

		server := &http.Server{Addr: ":" + strconv.Itoa(cmd.Int("port")), Handler: handler}

		go func() {
			defer wg.Done()

			slog.Info("serving", "address", server.Addr)

			err := server.ListenAndServe()
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				fmt.Fprintf(os.Stderr, "failed to start server: %s\n", err)
				quit <- os.Interrupt
			}
		}()

		signal.Notify(
			quit,
			syscall.SIGINT,
			syscall.SIGTERM,
			syscall.SIGHUP,
		)
		<-quit

		slog.Info("Server shutting down...")

		go func() {
			_ = server.Close()
		}()

		wg.Wait()
		return nil
	}

	app.Commands = append(app.Commands, &cli.Command{
		Name:      "password",
		Usage:     "Generate a password hash to use on the configuration",
		ArgsUsage: "[password]",
		Before: func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
			if cmd.NArg() != 1 {
				return ctx, errors.New("this command must have one and only one argument")
			}
			return ctx, nil
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			pwd := cmd.Args().First()
			hash, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
			if err != nil {
				return err
			}

			fmt.Println(base64.StdEncoding.EncodeToString(hash))
			return nil
		},
	})

	err = app.Run(context.Background(), os.Args)
	if err != nil {
		log.Fatal(err)
	}
}
