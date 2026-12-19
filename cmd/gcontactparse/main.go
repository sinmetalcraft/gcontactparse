package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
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
  parse  Fetch from Gmail (or read --in JSON/NDJSON) and parse Google Cloud notifications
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
	outPath := fs.String("out", "", "Write output to file instead of stdout")
	format := fs.String("format", "json", "Output format: json, ndjson (BigQuery NEWLINE_DELIMITED_JSON), summary")
	summary := fs.Bool("summary", false, "Print a concise human-readable summary (shorthand for --format summary)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	outFormat, err := resolveOutputFormat(*format, *summary)
	if err != nil {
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

	if outFormat == formatSummary {
		printFetchSummary(emails)
		return nil
	}

	return writeFormattedOutput(emails, outFormat, *outPath, "Fetched", len(emails))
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
	inPath := fs.String("in", "", "Read RawEmail JSON array or NDJSON from file instead of fetching from Gmail")
	label := fs.String("label", "google-cloud-notify", "Gmail label name (used when --in is empty)")
	query := fs.String("query", "", "Additional Gmail search query (used when --in is empty)")
	maxResults := fs.Int("max", 50, "Maximum number of messages to fetch (0 = all)")
	credentials := fs.String("credentials", "", "Path to credentials JSON (defaults to ADC / GOOGLE_APPLICATION_CREDENTIALS)")
	quotaProject := fs.String("quota-project", "", "Optional GCP quota project ID")
	outPath := fs.String("out", "", "Write parsed output to file instead of stdout")
	format := fs.String("format", "json", "Output format: json, ndjson (BigQuery NEWLINE_DELIMITED_JSON), summary")
	summary := fs.Bool("summary", false, "Print a concise summary without project IDs (shorthand for --format summary)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	outFormat, err := resolveOutputFormat(*format, *summary)
	if err != nil {
		return err
	}

	var emails []gcontactparse.RawEmail
	if *inPath != "" {
		raw, err := os.ReadFile(*inPath)
		if err != nil {
			return fmt.Errorf("read input file: %w", err)
		}
		emails, err = decodeInputEmails(raw)
		if err != nil {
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

	if outFormat == formatSummary {
		printParseSummary(parsed)
		return nil
	}

	return writeFormattedOutput(parsed, outFormat, *outPath, "Parsed", len(parsed))
}

type outputFormat string

const (
	formatJSON    outputFormat = "json"
	formatNDJSON  outputFormat = "ndjson"
	formatSummary outputFormat = "summary"
)

func resolveOutputFormat(flagVal string, summaryFlag bool) (outputFormat, error) {
	if summaryFlag {
		return formatSummary, nil
	}
	switch strings.ToLower(strings.TrimSpace(flagVal)) {
	case "", "json":
		return formatJSON, nil
	case "ndjson", "jsonl", "newline_delimited_json", "newline-delimited-json":
		return formatNDJSON, nil
	case "summary":
		return formatSummary, nil
	default:
		return "", fmt.Errorf("unsupported --format %q (expected json, ndjson, or summary)", flagVal)
	}
}

func decodeInputEmails(raw []byte) ([]gcontactparse.RawEmail, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, nil
	}
	if trimmed[0] == '[' {
		var emails []gcontactparse.RawEmail
		if err := json.Unmarshal(trimmed, &emails); err != nil {
			return nil, err
		}
		return emails, nil
	}
	// Support NDJSON input as well as JSON arrays.
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	var emails []gcontactparse.RawEmail
	for {
		var e gcontactparse.RawEmail
		if err := dec.Decode(&e); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		emails = append(emails, e)
	}
	return emails, nil
}

func writeFormattedOutput[T any](items []T, format outputFormat, outPath, verb string, count int) error {
	var buf bytes.Buffer
	switch format {
	case formatNDJSON:
		if err := gcontactparse.WriteNDJSON(&buf, items); err != nil {
			return fmt.Errorf("encode NDJSON: %w", err)
		}
	default:
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(items); err != nil {
			return fmt.Errorf("encode JSON: %w", err)
		}
	}

	if outPath != "" {
		if err := os.WriteFile(outPath, buf.Bytes(), 0o600); err != nil {
			return fmt.Errorf("write output file: %w", err)
		}
		fmt.Fprintf(os.Stderr, "%s %d items to %s (%s)\n", verb, count, outPath, format)
		return nil
	}

	_, err := os.Stdout.Write(buf.Bytes())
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
