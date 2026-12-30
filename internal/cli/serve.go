package cli

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"curiositycat/internal/app"
	"curiositycat/internal/config"
	"curiositycat/internal/crawler"
	"curiositycat/internal/gate"
	"curiositycat/internal/proof"
)

// shutdownGrace is well inside Docker's default stop timeout: no answer here takes longer than
// a DNS lookup.
const shutdownGrace = 5 * time.Second

func serveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Answer the proxy",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load(os.Getenv)
			if err != nil {
				return err
			}
			log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

			key := cfg.Key
			if key == nil {
				key = make([]byte, 32)
				rand.Read(key) // never fails: crypto/rand ends the program instead
				log.Info("no key is set, so every visitor is challenged again after a restart",
					"fix", config.KeyEnv+"=$(openssl rand -hex 32)")
			}

			srv := &http.Server{
				Addr: app.ListenAddr,
				Handler: gate.New(gate.Options{
					Keeper:         proof.NewKeeper(key, cfg.PassTTL, time.Now),
					Difficulty:     cfg.Difficulty,
					Crawlers:       crawler.New(net.DefaultResolver, time.Now),
					TrustedProxies: cfg.TrustedProxies,
					Log:            log,
				}),
				ReadTimeout:  10 * time.Second,
				WriteTimeout: 10 * time.Second,
				IdleTimeout:  120 * time.Second,
				ErrorLog:     slog.NewLogLogger(log.Handler(), slog.LevelWarn),
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			errc := make(chan error, 1)
			go func() { errc <- srv.ListenAndServe() }()
			log.Info("listening",
				"addr", app.ListenAddr,
				"version", app.Version,
				"difficulty", cfg.Difficulty,
				"pass_ttl", cfg.PassTTL.String(),
			)

			select {
			case err := <-errc:
				if errors.Is(err, http.ErrServerClosed) {
					return nil
				}
				return err
			case <-ctx.Done():
				stop()
				log.Info("shutting down")
				sctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
				defer cancel()
				return srv.Shutdown(sctx)
			}
		},
	}
}
