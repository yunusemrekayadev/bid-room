package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yunusemrekayadev/bid-room/api"
)

func run(ctx context.Context) error {
	vault, err := api.NewVault(os.Getenv("BID_MASTER_KEY"))
	if err != nil {
		return err
	}
	credentials, err := api.NewCredentials(os.Getenv("BIDDER_A_CODE"), os.Getenv("BIDDER_B_CODE"), os.Getenv("REVIEWER_CODE"))
	if err != nil {
		return err
	}
	config, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		return errors.New("invalid PostgreSQL configuration")
	}
	config.MaxConns = 12
	config.ConnConfig.RuntimeParams["statement_timeout"] = "4500"
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return err
	}
	defer pool.Close()
	server := &http.Server{
		Addr:              ":8080",
		Handler:           (api.API{Store: api.Store{DB: pool, Vault: vault}, Credentials: credentials}).Handler(),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 12 * time.Second,
		IdleTimeout: 45 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx },
	}
	result := make(chan error, 1)
	go func() { result <- server.ListenAndServe() }()
	select {
	case err := <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		stop, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		return server.Shutdown(stop)
	}
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx); err != nil {
		slog.Error("Bid API stopped", "error", err)
		os.Exit(1)
	}
}
