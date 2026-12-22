package downloader

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
)

// ValidateCSV checks that the file at path parses as CSV, that every row has at
// least minFields fields, and that it has at least minRows rows. It catches error
// pages, empty files and truncated files served with a 200 status.
func ValidateCSV(path string, comma rune, minFields, minRows int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.Comma = comma
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	r.ReuseRecord = true

	rows := 0
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("invalid CSV: %w", err)
		}
		rows++
		if len(record) < minFields {
			return fmt.Errorf("row %d has %d fields, expected at least %d", rows, len(record), minFields)
		}
	}
	if rows < minRows {
		return fmt.Errorf("only %d rows, expected at least %d", rows, minRows)
	}
	return nil
}
