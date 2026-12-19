package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/sinmetalcraft/gcontactparse"
	"github.com/sinmetalcraft/gcontactparse/gmail"
	"github.com/sinmetalcraft/gcontactparse/viewer"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	defaultAddr := "127.0.0.1:8080"
	if port := os.Getenv("PORT"); port != "" {
		defaultAddr = ":" + port
	}

	fs := flag.NewFlagSet("gcontactviewer", flag.ContinueOnError)
	addr := fs.String("addr", defaultAddr, "HTTP listen address (use 127.0.0.1:0 for an ephemeral port)")
	inPath := fs.String("in", "", "Load parsed or raw email JSON/NDJSON file instead of fetching from Gmail")
	empty := fs.Bool("empty", false, "Start with an empty viewer (load files via browser drag & drop)")
	label := fs.String("label", "google-cloud-notify", "Gmail label name (used when --in is empty and --empty is false)")
	query := fs.String("query", "", "Additional Gmail search query")
	maxResults := fs.Int("max", 50, "Maximum number of messages to fetch from Gmail (0 = all)")
	credentials := fs.String("credentials", "", "Path to credentials JSON (defaults to ADC / GOOGLE_APPLICATION_CREDENTIALS)")
	quotaProject := fs.String("quota-project", "", "Optional GCP quota project ID")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	var (
		items       []*gcontactparse.ParsedNotification
		sourceLabel string
		refreshFn   func(context.Context) ([]*gcontactparse.ParsedNotification, error)
		err         error
	)

	switch {
	case *empty:
		sourceLabel = "Local browser upload"
	case *inPath != "":
		sourceLabel = fmt.Sprintf("File: %s", *inPath)
		refreshFn = func(_ context.Context) ([]*gcontactparse.ParsedNotification, error) {
			return viewer.LoadInputFile(*inPath)
		}
		items, err = refreshFn(ctx)
		if err != nil {
			return err
		}
	default:
		var opts []gmail.ClientOption
		if *credentials != "" {
			opts = append(opts, gmail.WithCredentialsFile(*credentials))
		}
		if *quotaProject != "" {
			opts = append(opts, gmail.WithQuotaProject(*quotaProject))
		}
		client, err := gmail.NewClient(ctx, opts...)
		if err != nil {
			return err
		}
		fetchOpts := gmail.FetchOptions{
			Label:      *label,
			Query:      *query,
			MaxResults: *maxResults,
		}
		sourceLabel = fmt.Sprintf("Gmail label: %s", *label)
		if *label == "" && *query != "" {
			sourceLabel = fmt.Sprintf("Gmail query: %s", *query)
		}
		refreshFn = func(reqCtx context.Context) ([]*gcontactparse.ParsedNotification, error) {
			emails, err := client.FetchMessages(reqCtx, fetchOpts)
			if err != nil {
				return nil, err
			}
			return gcontactparse.ParseAll(emails)
		}
		items, err = refreshFn(ctx)
		if err != nil {
			return err
		}
	}

	handler, err := viewer.NewServer(viewer.Options{
		Notifications: items,
		SourceLabel:   sourceLabel,
		RefreshFunc:   refreshFn,
	})
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", *addr, err)
	}

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		boundAddr := listener.Addr().String()
		if strings.HasPrefix(boundAddr, "[::]:") {
			boundAddr = "127.0.0.1:" + strings.TrimPrefix(boundAddr, "[::]:")
		}
		fmt.Fprintf(os.Stderr, "gcontactviewer listening on http://%s (%d notifications from %s)\n", boundAddr, len(items), sourceLabel)
		if serveErr := srv.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	case serveErr := <-errCh:
		return serveErr
	}
}
