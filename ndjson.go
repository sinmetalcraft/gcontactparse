package gcontactparse

import (
	"encoding/json"
	"io"
)

// WriteNDJSON writes each element of items as a single-line JSON object
// terminated by a newline (BigQuery NEWLINE_DELIMITED_JSON / NDJSON format).
func WriteNDJSON[T any](w io.Writer, items []T) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, item := range items {
		if err := enc.Encode(item); err != nil {
			return err
		}
	}
	return nil
}
