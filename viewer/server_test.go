package viewer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sinmetalcraft/gcontactparse"
)

func TestDecodeNotifications_AllFormats(t *testing.T) {
	parsedItem := gcontactparse.ParsedNotification{
		MessageID: "msg-1",
		Subject:   "[Pricing Update] Sample",
		Category:  gcontactparse.CategoryBilling,
		Content:   gcontactparse.Content{Summary: "Summary", Body: "Body"},
		Projects:  []string{"example-proj-1"},
	}
	rawEmail := gcontactparse.RawEmail{
		ID:       "raw-1",
		Subject:  "[Legal Update] Sample Legal Notice",
		From:     "Google Cloud <CloudPlatform-noreply@google.com>",
		Date:     time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC),
		TextBody: "Hello Jane,\nYour affected projects are listed below:\n\nexample-proj-2",
	}

	parsedArr, _ := json.Marshal([]gcontactparse.ParsedNotification{parsedItem})
	parsedOne, _ := json.Marshal(parsedItem)
	rawArr, _ := json.Marshal([]gcontactparse.RawEmail{rawEmail})
	rawOne, _ := json.Marshal(rawEmail)

	cases := []struct {
		name     string
		input    []byte
		wantID   string
		wantCat  gcontactparse.Category
		wantProj string
	}{
		{"parsed json array", parsedArr, "msg-1", gcontactparse.CategoryBilling, "example-proj-1"},
		{"parsed ndjson", append(parsedOne, '\n'), "msg-1", gcontactparse.CategoryBilling, "example-proj-1"},
		{"raw json array", rawArr, "raw-1", gcontactparse.CategoryLegal, "example-proj-2"},
		{"raw ndjson", append(rawOne, '\n'), "raw-1", gcontactparse.CategoryLegal, "example-proj-2"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodeNotifications(tc.input)
			if err != nil {
				t.Fatalf("DecodeNotifications() error = %v", err)
			}
			if len(got) != 1 {
				t.Fatalf("len = %d, want 1", len(got))
			}
			if got[0].MessageID != tc.wantID {
				t.Errorf("MessageID = %q, want %q", got[0].MessageID, tc.wantID)
			}
			if got[0].Category != tc.wantCat {
				t.Errorf("Category = %q, want %q", got[0].Category, tc.wantCat)
			}
			if len(got[0].Projects) != 1 || got[0].Projects[0] != tc.wantProj {
				t.Errorf("Projects = %v, want [%s]", got[0].Projects, tc.wantProj)
			}
		})
	}
}

func TestServer_EndpointsAndSecurityHeaders(t *testing.T) {
	initial := []*gcontactparse.ParsedNotification{
		{
			MessageID: "msg-1",
			Subject:   "[Product Update] Sample",
			Category:  gcontactparse.CategoryProductUpdates,
			Date:      time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC),
			Content:   gcontactparse.Content{Summary: "Summary text", Body: "Body text"},
			Projects:  []string{"example-proj-1"},
		},
	}

	refreshed := append(append([]*gcontactparse.ParsedNotification(nil), initial...), &gcontactparse.ParsedNotification{
		MessageID: "msg-2",
		Subject:   "[Legal Update] Sample 2",
		Category:  gcontactparse.CategoryLegal,
		Date:      time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC),
		Content:   gcontactparse.Content{Summary: "Legal", Body: "Legal body"},
		Projects:  []string{},
	})

	srv, err := NewServer(Options{
		Notifications: initial,
		SourceLabel:   "test-source",
		RefreshFunc: func(_ context.Context) ([]*gcontactparse.ParsedNotification, error) {
			return refreshed, nil
		},
	})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}

	t.Run("GET / serves HTML with per-request CSP nonce and security headers", func(t *testing.T) {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "script-src 'nonce-") || !strings.Contains(csp, "require-trusted-types-for 'script'") {
			t.Errorf("unexpected CSP: %q", csp)
		}
		if rec.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("X-Frame-Options = %q, want DENY", rec.Header().Get("X-Frame-Options"))
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want nosniff", rec.Header().Get("X-Content-Type-Options"))
		}
		body := rec.Body.String()
		if strings.Contains(body, "__CSP_NONCE__") {
			t.Errorf("unreplaced __CSP_NONCE__ placeholder found in HTML")
		}
	})

	t.Run("GET /api/notifications returns JSON payload", func(t *testing.T) {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/notifications", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		var payload apiResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if payload.Count != 1 || !payload.CanRefresh || payload.Source != "test-source" {
			t.Errorf("unexpected payload: %+v", payload)
		}
	})

	t.Run("GET /api/export.ndjson returns valid NDJSON", func(t *testing.T) {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/export.ndjson", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		lines := strings.Split(strings.TrimSpace(rec.Body.String()), "\n")
		if len(lines) != 1 {
			t.Fatalf("ndjson lines = %d, want 1", len(lines))
		}
		var item gcontactparse.ParsedNotification
		if err := json.Unmarshal([]byte(lines[0]), &item); err != nil {
			t.Fatalf("invalid ndjson line: %v", err)
		}
		if item.MessageID != "msg-1" {
			t.Errorf("MessageID = %q, want msg-1", item.MessageID)
		}
	})

	t.Run("POST /api/refresh rejects cross-site and updates on same-origin", func(t *testing.T) {
		crossReq := httptest.NewRequest(http.MethodPost, "/api/refresh", nil)
		crossReq.Header.Set("Sec-Fetch-Site", "cross-site")
		crossRec := httptest.NewRecorder()
		srv.ServeHTTP(crossRec, crossReq)
		if crossRec.Code != http.StatusForbidden {
			t.Fatalf("cross-site refresh status = %d, want 403", crossRec.Code)
		}

		sameReq := httptest.NewRequest(http.MethodPost, "/api/refresh", nil)
		sameReq.Header.Set("Sec-Fetch-Site", "same-origin")
		sameRec := httptest.NewRecorder()
		srv.ServeHTTP(sameRec, sameReq)
		if sameRec.Code != http.StatusOK {
			t.Fatalf("same-origin refresh status = %d, want 200", sameRec.Code)
		}
		var payload apiResponse
		if err := json.Unmarshal(sameRec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("unmarshal refreshed payload: %v", err)
		}
		if payload.Count != 2 {
			t.Errorf("refreshed count = %d, want 2", payload.Count)
		}
	})
}
