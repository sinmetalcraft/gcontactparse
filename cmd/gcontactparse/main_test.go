package main

import (
	"testing"
)

func TestResolveOutputFormat(t *testing.T) {
	cases := []struct {
		flagVal     string
		summaryFlag bool
		want        outputFormat
		wantErr     bool
	}{
		{"", false, formatJSON, false},
		{"json", false, formatJSON, false},
		{"ndjson", false, formatNDJSON, false},
		{"jsonl", false, formatNDJSON, false},
		{"NEWLINE_DELIMITED_JSON", false, formatNDJSON, false},
		{"newline-delimited-json", false, formatNDJSON, false},
		{"summary", false, formatSummary, false},
		{"json", true, formatSummary, false},
		{"xml", false, "", true},
	}

	for _, tc := range cases {
		got, err := resolveOutputFormat(tc.flagVal, tc.summaryFlag)
		if (err != nil) != tc.wantErr {
			t.Errorf("resolveOutputFormat(%q, %v) err = %v, wantErr = %v", tc.flagVal, tc.summaryFlag, err, tc.wantErr)
		}
		if got != tc.want {
			t.Errorf("resolveOutputFormat(%q, %v) = %q, want %q", tc.flagVal, tc.summaryFlag, got, tc.want)
		}
	}
}

func TestDecodeInputEmails_ArrayAndNDJSON(t *testing.T) {
	arrInput := `[{"id":"1","subject":"Subj 1"},{"id":"2","subject":"Subj 2"}]`
	got, err := decodeInputEmails([]byte(arrInput))
	if err != nil {
		t.Fatalf("decodeInputEmails(array) error = %v", err)
	}
	if len(got) != 2 || got[0].ID != "1" || got[1].ID != "2" {
		t.Errorf("decodeInputEmails(array) = %+v", got)
	}

	ndjsonInput := "{\"id\":\"1\",\"subject\":\"Subj 1\"}\n{\"id\":\"2\",\"subject\":\"Subj 2\"}\n"
	got, err = decodeInputEmails([]byte(ndjsonInput))
	if err != nil {
		t.Fatalf("decodeInputEmails(ndjson) error = %v", err)
	}
	if len(got) != 2 || got[0].ID != "1" || got[1].ID != "2" {
		t.Errorf("decodeInputEmails(ndjson) = %+v", got)
	}
}
