package gmail

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	gmailapi "google.golang.org/api/gmail/v1"
)

// AuthorizedUserCredentials is the standard Google ADC authorized_user JSON format.
// It works directly with GOOGLE_APPLICATION_CREDENTIALS, Secret Manager volume mounts
// on Cloud Run, and option.WithAuthCredentialsFile(option.AuthorizedUser, ...).
type AuthorizedUserCredentials struct {
	Type           string `json:"type"`
	ClientID       string `json:"client_id"`
	ClientSecret   string `json:"client_secret"`
	RefreshToken   string `json:"refresh_token"`
	QuotaProjectID string `json:"quota_project_id,omitempty"`
}

// LoginOptions configures interactive OAuth 2.0 desktop login.
type LoginOptions struct {
	// ClientSecretPath is the path to the OAuth 2.0 Desktop client JSON downloaded from Google Cloud Console.
	ClientSecretPath string
	// OutputPath is where the resulting authorized_user JSON file will be written.
	OutputPath string
	// QuotaProjectID optionally sets quota_project_id in the written authorized_user JSON.
	QuotaProjectID string
	// Scopes defaults to gmail.GmailReadonlyScope when empty.
	Scopes []string
	// PromptWriter receives the authorization URL prompt (defaults to os.Stdout).
	PromptWriter io.Writer
}

// LoginWithClientSecret performs a local browser OAuth 2.0 Desktop flow with PKCE
// and writes a Google ADC-compatible authorized_user JSON file.
func LoginWithClientSecret(ctx context.Context, opts LoginOptions) (*AuthorizedUserCredentials, error) {
	if opts.ClientSecretPath == "" {
		return nil, errors.New("client secret path is required")
	}
	clientJSON, err := os.ReadFile(opts.ClientSecretPath)
	if err != nil {
		return nil, fmt.Errorf("read client secret file: %w", err)
	}

	scopes := opts.Scopes
	if len(scopes) == 0 {
		scopes = []string{gmailapi.GmailReadonlyScope}
	}

	oauthCfg, err := google.ConfigFromJSON(clientJSON, scopes...)
	if err != nil {
		return nil, fmt.Errorf("parse OAuth client JSON: %w", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen for OAuth callback: %w", err)
	}
	defer listener.Close()

	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return nil, errors.New("unexpected listener address type")
	}
	oauthCfg.RedirectURL = fmt.Sprintf("http://127.0.0.1:%d/callback", addr.Port)

	state, err := randomURLSafeString(32)
	if err != nil {
		return nil, fmt.Errorf("generate OAuth state: %w", err)
	}
	verifier := oauth2.GenerateVerifier()

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != state {
			http.Error(w, "invalid OAuth state", http.StatusBadRequest)
			select {
			case errCh <- errors.New("OAuth callback state mismatch"):
			default:
			}
			return
		}
		if errParam := r.URL.Query().Get("error"); errParam != "" {
			http.Error(w, "authorization failed: "+errParam, http.StatusBadRequest)
			select {
			case errCh <- fmt.Errorf("OAuth authorization error: %s", errParam):
			default:
			}
			return
		}
		code := r.URL.Query().Get("code")
		if code == "" {
			http.Error(w, "missing authorization code", http.StatusBadRequest)
			select {
			case errCh <- errors.New("missing authorization code in callback"):
			default:
			}
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<html><body><h1>Authorization succeeded</h1><p>You may close this tab and return to the terminal.</p></body></html>")
		select {
		case codeCh <- code:
		default:
		}
	})

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		if serveErr := srv.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			select {
			case errCh <- serveErr:
			default:
			}
		}
	}()
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	authURL := oauthCfg.AuthCodeURL(
		state,
		oauth2.AccessTypeOffline,
		oauth2.ApprovalForce,
		oauth2.S256ChallengeOption(verifier),
	)

	out := opts.PromptWriter
	if out == nil {
		out = os.Stdout
	}
	fmt.Fprintf(out, "Open the following URL in your browser to authorize Gmail read-only access:\n\n%s\n\nWaiting for callback on %s ...\n", authURL, oauthCfg.RedirectURL)

	var code string
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case err := <-errCh:
		return nil, err
	case code = <-codeCh:
	}

	tok, err := oauthCfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, fmt.Errorf("exchange authorization code: %w", err)
	}
	if tok.RefreshToken == "" {
		return nil, errors.New("no refresh token returned; revoke existing app access in Google Account settings and retry")
	}

	creds := &AuthorizedUserCredentials{
		Type:           "authorized_user",
		ClientID:       oauthCfg.ClientID,
		ClientSecret:   oauthCfg.ClientSecret,
		RefreshToken:   tok.RefreshToken,
		QuotaProjectID: opts.QuotaProjectID,
	}

	if opts.OutputPath != "" {
		if err := os.MkdirAll(filepath.Dir(opts.OutputPath), 0o700); err != nil {
			return nil, fmt.Errorf("create output directory: %w", err)
		}
		data, err := json.MarshalIndent(creds, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("marshal credentials: %w", err)
		}
		data = append(data, '\n')
		if err := os.WriteFile(opts.OutputPath, data, 0o600); err != nil {
			return nil, fmt.Errorf("write credentials file: %w", err)
		}
	}

	return creds, nil
}

func randomURLSafeString(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
