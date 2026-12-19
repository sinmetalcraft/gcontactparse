package gcontactparse

import "time"

// RawEmail represents an email message fetched from Gmail or loaded from another source.
type RawEmail struct {
	ID           string              `json:"id"`
	ThreadID     string              `json:"threadId,omitempty"`
	Subject      string              `json:"subject"`
	From         string              `json:"from"`
	To           string              `json:"to,omitempty"`
	Date         time.Time           `json:"date"`
	Snippet      string              `json:"snippet,omitempty"`
	LabelIDs     []string            `json:"labelIds,omitempty"`
	Headers      map[string][]string `json:"headers,omitempty"`
	TextBody     string              `json:"textBody,omitempty"`
	HTMLBody     string              `json:"htmlBody,omitempty"`
	Attachments  []Attachment        `json:"attachments,omitempty"`
	InternalDate int64               `json:"internalDate,omitempty"`
}

// Attachment represents metadata (and optional content) of an email attachment.
type Attachment struct {
	Filename     string `json:"filename"`
	MimeType     string `json:"mimeType"`
	AttachmentID string `json:"attachmentId,omitempty"`
	Size         int64  `json:"size,omitempty"`
	Data         []byte `json:"data,omitempty"`
}

// Header returns the first value for the given header name (case-insensitive).
func (e RawEmail) Header(name string) string {
	for k, vals := range e.Headers {
		if equalFoldASCII(k, name) && len(vals) > 0 {
			return vals[0]
		}
	}
	return ""
}

func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
