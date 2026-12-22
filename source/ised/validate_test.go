package ised

import (
	"archive/zip"
	"os"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	row := strings.Repeat("x;", 17) + "x\n"
	tests := []struct {
		name    string
		file    string
		data    string
		wantErr bool
	}{
		{"valid", "amateur_delim.txt", strings.Repeat(row, minRows), false},
		{"too few rows", "amateur_delim.txt", row, true},
		{"short row", "amateur_delim.txt", "x;x\n" + strings.Repeat(row, minRows), true},
		{"data file missing", "other.txt", strings.Repeat(row, minRows), true},
	}

	// One shared directory, so a file left by an earlier case would be noticed.
	t.Chdir(t.TempDir())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := os.Create("ised.zip")
			if err != nil {
				t.Fatal(err)
			}
			w := zip.NewWriter(f)
			entry, err := w.Create(tt.file)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entry.Write([]byte(tt.data)); err != nil {
				t.Fatal(err)
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			f.Close()

			if err := validate("ised.zip"); (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}

	if err := os.WriteFile("ised.zip", []byte("<html>"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validate("ised.zip"); err == nil {
		t.Error("expected an error for a file that isn't a zip")
	}
}
