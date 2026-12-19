package gcontactparse

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestWriteNDJSON(t *testing.T) {
	items := []*ParsedNotification{
		{
			MessageID: "msg-1",
			Subject:   "[Pricing Update] Sample 1",
			From:      "Google Cloud <CloudPlatform-noreply@google.com>",
			Date:      time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC),
			Category:  CategoryBilling,
			Content: Content{
				Summary: "Pricing update summary.",
				Body:    "Line 1\nLine 2",
			},
			Projects: []string{"example-proj-1"},
		},
		{
			MessageID: "msg-2",
			Subject:   "[Legal Update] Sample 2",
			From:      "Google Cloud <CloudPlatform-noreply@google.com>",
			Date:      time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC),
			Category:  CategoryLegal,
			Content: Content{
				Summary: "Legal update summary.",
				Body:    "Body text",
			},
			Projects: []string{},
		},
	}

	var buf bytes.Buffer
	if err := WriteNDJSON(&buf, items); err != nil {
		t.Fatalf("WriteNDJSON() error = %v", err)
	}

	raw := buf.String()
	if !strings.HasSuffix(raw, "\n") {
		t.Fatalf("expected trailing newline, got %q", raw)
	}
	lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("line count = %d, want 2", len(lines))
	}

	// Verify HTML characters like '<' and '>' in From are not escaped as \u003c / \u003e.
	if strings.Contains(lines[0], `\u003c`) {
		t.Errorf("unexpected HTML escaping in NDJSON line: %s", lines[0])
	}

	for i, line := range lines {
		var got ParsedNotification
		if err := json.Unmarshal([]byte(line), &got); err != nil {
			t.Fatalf("line %d is not valid JSON: %v\nline=%s", i, err, line)
		}
		if got.MessageID != items[i].MessageID {
			t.Errorf("line %d MessageID = %q, want %q", i, got.MessageID, items[i].MessageID)
		}
		if got.Category != items[i].Category {
			t.Errorf("line %d Category = %q, want %q", i, got.Category, items[i].Category)
		}
	}
}

func TestWriteNDJSON_Empty(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteNDJSON(&buf, []*ParsedNotification{}); err != nil {
		t.Fatalf("WriteNDJSON() error = %v", err)
	}
	if buf.Len() != 0 {
		t.Errorf("expected empty output for empty slice, got %q", buf.String())
	}
}
