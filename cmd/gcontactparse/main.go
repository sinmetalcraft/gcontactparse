package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sinmetalcraft/gcontactparse"
	"github.com/sinmetalcraft/gcontactparse/gmail"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "auth":
		err = runAuth(ctx, os.Args[2:])
	case "fetch":
		err = runFetch(ctx, os.Args[2:])
	case "parse":
		err = runParse(ctx, os.Args[2:])
	case "-h", "--help", "help":
		printUsage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `Usage: gcontactparse <command> [flags]

Commands:
  auth   Run OAuth 2.0 desktop login and save an ADC-compatible authorized_user JSON file
  fetch  Fetch emails from Gmail by label/query
  parse  Fetch from Gmail (or read --in JSON) and parse Google Cloud notifications
`)
}

func runAuth(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("auth", flag.ContinueOnError)
	clientSecret := fs.String("client-secret", "", "Path to OAuth 2.0 Desktop client secret JSON (required)")
	outPath := fs.String("out", "authorized_user.json", "Output path for authorized_user JSON")
	quotaProject := fs.String("quota-project", "", "Optional GCP quota project ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *clientSecret == "" {
		return errors.New("--client-secret is required")
	}

	_, err := gmail.LoginWithClientSecret(ctx, gmail.LoginOptions{
		ClientSecretPath: *clientSecret,
		OutputPath:       *outPath,
		QuotaProjectID:   *quotaProject,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Saved authorized_user credentials to %s\n", *outPath)
	return nil
}

func runFetch(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("fetch", flag.ContinueOnError)
	label := fs.String("label", "google-cloud-notify", "Gmail label name")
	query := fs.String("query", "", "Additional Gmail search query")
	maxResults := fs.Int("max", 50, "Maximum number of messages to fetch (0 = all)")
	credentials := fs.String("credentials", "", "Path to credentials JSON (defaults to ADC / GOOGLE_APPLICATION_CREDENTIALS)")
	quotaProject := fs.String("quota-project", "", "Optional GCP quota project ID")
	outPath := fs.String("out", "", "Write JSON output to file instead of stdout")
	summary := fs.Bool("summary", false, "Print a concise human-readable summary instead of JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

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

	emails, err := client.FetchMessages(ctx, gmail.FetchOptions{
		Label:      *label,
		Query:      *query,
		MaxResults: *maxResults,
	})
	if err != nil {
		return err
	}

	if *summary {
		printFetchSummary(emails)
		return nil
	}

	data, err := json.MarshalIndent(emails, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal emails: %w", err)
	}
	data = append(data, '\n')

	if *outPath != "" {
		if err := os.WriteFile(*outPath, data, 0o600); err != nil {
			return fmt.Errorf("write output file: %w", err)
		}
		fmt.Fprintf(os.Stderr, "Fetched %d messages to %s\n", len(emails), *outPath)
		return nil
	}

	_, err = os.Stdout.Write(data)
	return err
}

func printFetchSummary(emails []gcontactparse.RawEmail) {
	fmt.Printf("Fetched %d messages\n\n", len(emails))
	for i, e := range emails {
		fmt.Printf("[%d] %s | %s\n    From: %s\n    Subject: %s\n    TextLen: %d, HTMLLen: %d, Attachments: %d\n",
			i+1,
			e.Date.Format(time.RFC3339),
			e.ID,
			e.From,
			e.Subject,
			len(e.TextBody),
			len(e.HTMLBody),
			len(e.Attachments),
		)
	}
}

func runParse(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("parse", flag.ContinueOnError)
	inPath := fs.String("in", "", "Read RawEmail JSON array from file instead of fetching from Gmail")
	label := fs.String("label", "google-cloud-notify", "Gmail label name (used when --in is empty)")
	query := fs.String("query", "", "Additional Gmail search query (used when --in is empty)")
	maxResults := fs.Int("max", 50, "Maximum number of messages to fetch (0 = all)")
	credentials := fs.String("credentials", "", "Path to credentials JSON (defaults to ADC / GOOGLE_APPLICATION_CREDENTIALS)")
	quotaProject := fs.String("quota-project", "", "Optional GCP quota project ID")
	outPath := fs.String("out", "", "Write parsed JSON output to file instead of stdout")
	summary := fs.Bool("summary", false, "Print a concise summary (without printing project IDs) instead of JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	var emails []gcontactparse.RawEmail
	if *inPath != "" {
		raw, err := os.ReadFile(*inPath)
		if err != nil {
			return fmt.Errorf("read input file: %w", err)
		}
		if err := json.Unmarshal(raw, &emails); err != nil {
			return fmt.Errorf("unmarshal input emails: %w", err)
		}
	} else {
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
		emails, err = client.FetchMessages(ctx, gmail.FetchOptions{
			Label:      *label,
			Query:      *query,
			MaxResults: *maxResults,
		})
		if err != nil {
			return err
		}
	}

	parsed, err := gcontactparse.ParseAll(emails)
	if err != nil {
		return err
	}

	if *summary {
		printParseSummary(parsed)
		return nil
	}

	data, err := json.MarshalIndent(parsed, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal parsed notifications: %w", err)
	}
	data = append(data, '\n')

	if *outPath != "" {
		if err := os.WriteFile(*outPath, data, 0o600); err != nil {
			return fmt.Errorf("write output file: %w", err)
		}
		fmt.Fprintf(os.Stderr, "Parsed %d notifications to %s\n", len(parsed), *outPath)
		return nil
	}

	_, err = os.Stdout.Write(data)
	return err
}

func printParseSummary(items []*gcontactparse.ParsedNotification) {
	fmt.Printf("Parsed %d notifications\n\n", len(items))
	for i, n := range items {
		fmt.Printf("[%2d] %-19s (%-24s) | lang=%s | proj=%2d (grp=%d) | bill=%d | %s\n",
			i+1,
			n.Category,
			n.CategorySource,
			n.Language,
			len(n.Projects),
			len(n.ProjectGroups),
			len(n.BillingAccounts),
			n.Subject,
		)
	}
}
