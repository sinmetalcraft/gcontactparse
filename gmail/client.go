package gmail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"strings"
	"time"

	gmailapi "google.golang.org/api/gmail/v1"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"

	"github.com/sinmetalcraft/gcontactparse"
)

// Client fetches emails from the Gmail API.
type Client struct {
	service *gmailapi.Service
	userID  string
}

type clientConfig struct {
	userID          string
	credentialsFile string
	credentialsJSON []byte
	quotaProject    string
	clientOptions   []option.ClientOption
}

// ClientOption configures a Gmail Client.
type ClientOption func(*clientConfig)

// WithUserID sets the Gmail user ID (default: "me").
func WithUserID(userID string) ClientOption {
	return func(c *clientConfig) {
		if userID != "" {
			c.userID = userID
		}
	}
}

// WithCredentialsFile authenticates using a JSON credentials file
// (supports Google authorized_user JSON and service_account JSON).
func WithCredentialsFile(path string) ClientOption {
	return func(c *clientConfig) {
		c.credentialsFile = path
	}
}

// WithCredentialsJSON authenticates using raw JSON credentials bytes
// (for example, loaded from Cloud Run Secret Manager environment variables).
func WithCredentialsJSON(data []byte) ClientOption {
	return func(c *clientConfig) {
		c.credentialsJSON = append([]byte(nil), data...)
	}
}

// WithQuotaProject overrides the quota project header on API requests.
func WithQuotaProject(projectID string) ClientOption {
	return func(c *clientConfig) {
		c.quotaProject = projectID
	}
}

// WithGoogleClientOptions appends raw google.golang.org/api/option.ClientOption values.
func WithGoogleClientOptions(opts ...option.ClientOption) ClientOption {
	return func(c *clientConfig) {
		c.clientOptions = append(c.clientOptions, opts...)
	}
}

// NewClient creates a Gmail API client.
// When neither WithCredentialsFile nor WithCredentialsJSON is provided,
// it uses Application Default Credentials (ADC), including GOOGLE_APPLICATION_CREDENTIALS.
func NewClient(ctx context.Context, opts ...ClientOption) (*Client, error) {
	cfg := &clientConfig{
		userID: "me",
	}
	for _, opt := range opts {
		if opt != nil {
			opt(cfg)
		}
	}

	apiOpts := []option.ClientOption{
		option.WithScopes(gmailapi.GmailReadonlyScope),
	}

	switch {
	case len(cfg.credentialsJSON) > 0:
		credType, err := detectCredentialsType(cfg.credentialsJSON)
		if err != nil {
			return nil, err
		}
		apiOpts = append(apiOpts, option.WithAuthCredentialsJSON(credType, cfg.credentialsJSON))
	case cfg.credentialsFile != "":
		data, err := os.ReadFile(cfg.credentialsFile)
		if err != nil {
			return nil, fmt.Errorf("read credentials file: %w", err)
		}
		credType, err := detectCredentialsType(data)
		if err != nil {
			return nil, err
		}
		apiOpts = append(apiOpts, option.WithAuthCredentialsJSON(credType, data))
	}

	if cfg.quotaProject != "" {
		apiOpts = append(apiOpts, option.WithQuotaProject(cfg.quotaProject))
	}
	apiOpts = append(apiOpts, cfg.clientOptions...)

	svc, err := gmailapi.NewService(ctx, apiOpts...)
	if err != nil {
		return nil, fmt.Errorf("create gmail service: %w", err)
	}

	return &Client{
		service: svc,
		userID:  cfg.userID,
	}, nil
}

func detectCredentialsType(data []byte) (option.CredentialsType, error) {
	var meta struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return "", fmt.Errorf("parse credentials JSON: %w", err)
	}
	switch meta.Type {
	case "authorized_user":
		return option.AuthorizedUser, nil
	case "service_account":
		return option.ServiceAccount, nil
	default:
		return "", fmt.Errorf("unsupported credentials type %q (expected authorized_user or service_account)", meta.Type)
	}
}

// FetchOptions specifies which messages to fetch from Gmail.
type FetchOptions struct {
	// Label is a Gmail label name (e.g., "google-cloud-notify").
	Label string
	// Query is an optional Gmail search query (e.g., "after:2025/01/01").
	Query string
	// MaxResults caps the number of messages fetched (0 fetches all matching messages).
	MaxResults int
	// IncludeSpamTrash includes messages from SPAM and TRASH when true.
	IncludeSpamTrash bool
	// FetchAttachmentData downloads attachment bodies for non-empty attachments when true.
	FetchAttachmentData bool
}

// FindLabelID resolves a Gmail label name (or ID) to its canonical label ID.
func (c *Client) FindLabelID(ctx context.Context, labelName string) (string, error) {
	if labelName == "" {
		return "", errors.New("label name is empty")
	}
	res, err := doWithRetry(ctx, func() (*gmailapi.ListLabelsResponse, error) {
		return c.service.Users.Labels.List(c.userID).Context(ctx).Do()
	})
	if err != nil {
		return "", fmt.Errorf("list gmail labels: %w", err)
	}
	var caseInsensitiveMatch string
	for _, l := range res.Labels {
		if l.Name == labelName || l.Id == labelName {
			return l.Id, nil
		}
		if strings.EqualFold(l.Name, labelName) {
			caseInsensitiveMatch = l.Id
		}
	}
	if caseInsensitiveMatch != "" {
		return caseInsensitiveMatch, nil
	}
	return "", fmt.Errorf("gmail label %q not found", labelName)
}

// FetchMessages retrieves full messages matching the given options.
func (c *Client) FetchMessages(ctx context.Context, opts FetchOptions) ([]gcontactparse.RawEmail, error) {
	var labelIDs []string
	if opts.Label != "" {
		labelID, err := c.FindLabelID(ctx, opts.Label)
		if err != nil {
			return nil, err
		}
		labelIDs = append(labelIDs, labelID)
	}

	var messageIDs []string
	pageToken := ""
	for {
		call := c.service.Users.Messages.List(c.userID).Context(ctx)
		if len(labelIDs) > 0 {
			call = call.LabelIds(labelIDs...)
		}
		if opts.Query != "" {
			call = call.Q(opts.Query)
		}
		if opts.IncludeSpamTrash {
			call = call.IncludeSpamTrash(true)
		}
		if pageToken != "" {
			call = call.PageToken(pageToken)
		}
		pageSize := int64(500)
		if opts.MaxResults > 0 {
			remaining := opts.MaxResults - len(messageIDs)
			if remaining <= 0 {
				break
			}
			if int64(remaining) < pageSize {
				pageSize = int64(remaining)
			}
		}
		call = call.MaxResults(pageSize)

		resp, err := doWithRetry(ctx, func() (*gmailapi.ListMessagesResponse, error) {
			return call.Do()
		})
		if err != nil {
			return nil, fmt.Errorf("list gmail messages: %w", err)
		}
		for _, m := range resp.Messages {
			messageIDs = append(messageIDs, m.Id)
			if opts.MaxResults > 0 && len(messageIDs) >= opts.MaxResults {
				break
			}
		}
		if resp.NextPageToken == "" || (opts.MaxResults > 0 && len(messageIDs) >= opts.MaxResults) {
			break
		}
		pageToken = resp.NextPageToken
	}

	emails := make([]gcontactparse.RawEmail, 0, len(messageIDs))
	for _, id := range messageIDs {
		msg, err := doWithRetry(ctx, func() (*gmailapi.Message, error) {
			return c.service.Users.Messages.Get(c.userID, id).Format("full").Context(ctx).Do()
		})
		if err != nil {
			return nil, fmt.Errorf("get gmail message %s: %w", id, err)
		}
		email, err := DecodeMessage(msg)
		if err != nil {
			return nil, fmt.Errorf("decode gmail message %s: %w", id, err)
		}
		if opts.FetchAttachmentData {
			for i := range email.Attachments {
				att := &email.Attachments[i]
				if len(att.Data) == 0 && att.AttachmentID != "" {
					body, err := doWithRetry(ctx, func() (*gmailapi.MessagePartBody, error) {
						return c.service.Users.Messages.Attachments.Get(c.userID, id, att.AttachmentID).Context(ctx).Do()
					})
					if err != nil {
						return nil, fmt.Errorf("get attachment %s for message %s: %w", att.AttachmentID, id, err)
					}
					decoded, err := decodeBase64URL(body.Data)
					if err != nil {
						return nil, fmt.Errorf("decode attachment %s for message %s: %w", att.AttachmentID, id, err)
					}
					att.Data = decoded
				}
			}
		}
		emails = append(emails, email)
	}

	return emails, nil
}

func doWithRetry[T any](ctx context.Context, fn func() (T, error)) (T, error) {
	var zero T
	backoff := 1 * time.Second
	const maxAttempts = 6

	for attempt := 0; attempt < maxAttempts; attempt++ {
		res, err := fn()
		if err == nil {
			return res, nil
		}
		if !isRetryableAPIError(err) || attempt == maxAttempts-1 {
			return zero, err
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return zero, ctx.Err()
		case <-timer.C:
		}
		backoff *= 2
		if backoff > 32*time.Second {
			backoff = 32 * time.Second
		}
	}
	return zero, errors.New("retry attempts exhausted")
}

func isRetryableAPIError(err error) bool {
	var apiErr *googleapi.Error
	if !errors.As(err, &apiErr) {
		return false
	}
	if apiErr.Code == 429 || (apiErr.Code >= 500 && apiErr.Code < 600) {
		return true
	}
	if apiErr.Code == 403 {
		for _, item := range apiErr.Errors {
			switch item.Reason {
			case "rateLimitExceeded", "userRateLimitExceeded", "quotaExceeded":
				return true
			}
		}
	}
	return false
}

// DecodeMessage converts a Gmail API Message into a RawEmail.
func DecodeMessage(msg *gmailapi.Message) (gcontactparse.RawEmail, error) {
	if msg == nil {
		return gcontactparse.RawEmail{}, errors.New("nil gmail message")
	}

	email := gcontactparse.RawEmail{
		ID:           msg.Id,
		ThreadID:     msg.ThreadId,
		Snippet:      msg.Snippet,
		LabelIDs:     append([]string(nil), msg.LabelIds...),
		Headers:      make(map[string][]string),
		InternalDate: msg.InternalDate,
	}

	if msg.InternalDate > 0 {
		email.Date = time.UnixMilli(msg.InternalDate).UTC()
	}

	if msg.Payload != nil {
		for _, h := range msg.Payload.Headers {
			email.Headers[h.Name] = append(email.Headers[h.Name], h.Value)
			switch strings.ToLower(h.Name) {
			case "subject":
				email.Subject = h.Value
			case "from":
				email.From = h.Value
			case "to":
				email.To = h.Value
			case "date":
				if t, err := mail.ParseDate(h.Value); err == nil {
					email.Date = t.UTC()
				}
			}
		}

		var textParts []string
		var htmlParts []string
		if err := extractParts(msg.Payload, &textParts, &htmlParts, &email.Attachments); err != nil {
			return gcontactparse.RawEmail{}, err
		}
		email.TextBody = strings.Join(textParts, "\n")
		email.HTMLBody = strings.Join(htmlParts, "\n")
	}

	return email, nil
}

func extractParts(part *gmailapi.MessagePart, textParts, htmlParts *[]string, attachments *[]gcontactparse.Attachment) error {
	if part == nil {
		return nil
	}

	mimeType := strings.ToLower(strings.TrimSpace(part.MimeType))
	if part.Filename != "" {
		att := gcontactparse.Attachment{
			Filename: part.Filename,
			MimeType: mimeType,
		}
		if part.Body != nil {
			att.AttachmentID = part.Body.AttachmentId
			att.Size = part.Body.Size
			if part.Body.Data != "" {
				b, err := decodeBase64URL(part.Body.Data)
				if err != nil {
					return err
				}
				att.Data = b
			}
		}
		*attachments = append(*attachments, att)
		return nil
	}

	if len(part.Parts) > 0 {
		for _, child := range part.Parts {
			if err := extractParts(child, textParts, htmlParts, attachments); err != nil {
				return err
			}
		}
		return nil
	}

	if part.Body == nil || part.Body.Data == "" {
		return nil
	}

	decoded, err := decodeBase64URL(part.Body.Data)
	if err != nil {
		return err
	}
	switch {
	case strings.HasPrefix(mimeType, "text/plain"):
		*textParts = append(*textParts, string(decoded))
	case strings.HasPrefix(mimeType, "text/html"):
		*htmlParts = append(*htmlParts, string(decoded))
	}
	return nil
}

func decodeBase64URL(s string) ([]byte, error) {
	// Gmail API uses base64url without padding, though padded inputs can occur in tests.
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(s)
}
