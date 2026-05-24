package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	zfsdriver "github.com/TrilliumIT/docker-zfs-plugin/zfs"
	"github.com/coreos/go-systemd/activation"
	"github.com/docker/go-plugins-helpers/volume"
	log "github.com/sirupsen/logrus"
	"github.com/urfave/cli/v3"
)

// version is injected at build time via -ldflags "-X main.version=...".
var version = "dev"

const shutdownTimeout = 10 * time.Second

func main() {
	verbose := false
	cmd := &cli.Command{
		Name:    "docker-zfs-plugin",
		Usage:   "Docker ZFS Plugin",
		Version: version,
		Flags: []cli.Flag{
			&cli.StringSliceFlag{
				Name:  "dataset-name",
				Usage: "Name of the ZFS dataset to be used. It will be created if it doesn't exist.",
			},
			&cli.BoolFlag{
				Name:        "verbose",
				Usage:       "verbose output",
				Destination: &verbose,
			},
		},
		Before: func(ctx context.Context, _ *cli.Command) (context.Context, error) {
			if verbose {
				log.SetLevel(log.DebugLevel)
			}
			return ctx, nil
		},
		Action: run,
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.WithError(err).Error("application error")
		os.Exit(1)
	}
}

func run(_ context.Context, cmd *cli.Command) error {
	datasets := cmd.StringSlice("dataset-name")
	if len(datasets) == 0 {
		return errors.New("zfs dataset name is a required field")
	}

	d, err := zfsdriver.NewZfsDriver(datasets...)
	if err != nil {
		return err
	}
	h := volume.NewHandler(d)
	errCh := make(chan error, 1)

	listeners, _ := activation.Listeners() // coreos: never returns an error
	if len(listeners) > 1 {
		log.Warn("driver does not support multiple sockets")
	}
	if len(listeners) == 0 {
		log.Debug("launching volume handler.")
		go func() { errCh <- h.ServeUnix("zfs", 0) }()
	} else {
		l := listeners[0]
		log.WithField("listener", l.Addr().String()).Debug("launching volume handler")
		go func() { errCh <- h.Serve(l) }()
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var (
		runErr         error
		shutdownNeeded bool
	)
	select {
	case serveErr := <-errCh:
		// Serve returned before any signal arrived; the goroutine has exited,
		// so we must not block on errCh again below.
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			log.WithError(serveErr).Error("error running handler")
			runErr = serveErr
		}
	case <-sigCtx.Done():
		shutdownNeeded = true
	}

	if !shutdownNeeded {
		return runErr
	}

	toCtx, toCtxCancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer toCtxCancel()
	if sErr := h.Shutdown(toCtx); sErr != nil {
		log.WithError(sErr).Error("error shutting down handler")
		runErr = errors.Join(runErr, sErr)
	}

	if hErr := <-errCh; hErr != nil && !errors.Is(hErr, http.ErrServerClosed) {
		log.WithError(hErr).Error("error in handler after shutdown")
		runErr = errors.Join(runErr, hErr)
	}

	return runErr
}
