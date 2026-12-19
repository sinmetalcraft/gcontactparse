package gmail

import (
	"encoding/base64"
	"net/http"
	"testing"

	gmailapi "google.golang.org/api/gmail/v1"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

func TestDecodeMessage_MultipartAndAttachment(t *testing.T) {
	plain := "Hello Jane,\nYour affected projects are listed below:\n\nexample-project-1"
	html := "<p>Hello Jane,</p><p>example-project-1</p>"

	msg := &gmailapi.Message{
		Id:           "19abc123",
		ThreadId:     "19abc000",
		Snippet:      "Hello Jane",
		LabelIds:     []string{"Label_1"},
		InternalDate: 1797600000000,
		Payload: &gmailapi.MessagePart{
			MimeType: "multipart/mixed",
			Headers: []*gmailapi.MessagePartHeader{
				{Name: "Subject", Value: "[Product Update] Sample Notice"},
				{Name: "From", Value: "Google Cloud <CloudPlatform-noreply@google.com>"},
				{Name: "To", Value: "admin@example.com"},
				{Name: "Date", Value: "Fri, 18 Dec 2026 09:00:00 +0000"},
				{Name: "X-Custom-Header", Value: "custom-val"},
			},
			Parts: []*gmailapi.MessagePart{
				{
					MimeType: "multipart/alternative",
					Parts: []*gmailapi.MessagePart{
						{
							MimeType: "text/plain",
							Body:     &gmailapi.MessagePartBody{Data: base64.RawURLEncoding.EncodeToString([]byte(plain))},
						},
						{
							MimeType: "text/html",
							Body:     &gmailapi.MessagePartBody{Data: base64.RawURLEncoding.EncodeToString([]byte(html))},
						},
					},
				},
				{
					MimeType: "text/csv",
					Filename: "projects.csv",
					Body: &gmailapi.MessagePartBody{
						AttachmentId: "att-1",
						Size:         128,
					},
				},
			},
		},
	}

	got, err := DecodeMessage(msg)
	if err != nil {
		t.Fatalf("DecodeMessage() error = %v", err)
	}
	if got.ID != "19abc123" {
		t.Errorf("ID = %q, want 19abc123", got.ID)
	}
	if got.Subject != "[Product Update] Sample Notice" {
		t.Errorf("Subject = %q", got.Subject)
	}
	if got.TextBody != plain {
		t.Errorf("TextBody = %q, want %q", got.TextBody, plain)
	}
	if got.HTMLBody != html {
		t.Errorf("HTMLBody = %q, want %q", got.HTMLBody, html)
	}
	if got.Header("x-custom-header") != "custom-val" {
		t.Errorf("Header(x-custom-header) = %q, want custom-val", got.Header("x-custom-header"))
	}
	if len(got.Attachments) != 1 || got.Attachments[0].Filename != "projects.csv" || got.Attachments[0].AttachmentID != "att-1" {
		t.Errorf("Attachments = %+v", got.Attachments)
	}
}

func TestDetectCredentialsType(t *testing.T) {
	cases := []struct {
		name    string
		json    string
		want    option.CredentialsType
		wantErr bool
	}{
		{
			name: "authorized_user",
			json: `{"type":"authorized_user","client_id":"a","client_secret":"b","refresh_token":"c"}`,
			want: option.AuthorizedUser,
		},
		{
			name: "service_account",
			json: `{"type":"service_account","client_email":"sa@example.iam.gserviceaccount.com"}`,
			want: option.ServiceAccount,
		},
		{
			name:    "unsupported",
			json:    `{"type":"external_account"}`,
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := detectCredentialsType([]byte(tc.json))
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("got = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIsRetryableAPIError(t *testing.T) {
	if !isRetryableAPIError(&googleapi.Error{Code: http.StatusTooManyRequests}) {
		t.Error("expected 429 to be retryable")
	}
	if !isRetryableAPIError(&googleapi.Error{
		Code:   http.StatusForbidden,
		Errors: []googleapi.ErrorItem{{Reason: "rateLimitExceeded"}},
	}) {
		t.Error("expected 403 rateLimitExceeded to be retryable")
	}
	if isRetryableAPIError(&googleapi.Error{
		Code:   http.StatusForbidden,
		Errors: []googleapi.ErrorItem{{Reason: "forbidden"}},
	}) {
		t.Error("expected 403 forbidden not to be retryable")
	}
	if !isRetryableAPIError(&googleapi.Error{Code: http.StatusServiceUnavailable}) {
		t.Error("expected 503 to be retryable")
	}
	if isRetryableAPIError(&googleapi.Error{Code: http.StatusNotFound}) {
		t.Error("expected 404 not to be retryable")
	}
}
