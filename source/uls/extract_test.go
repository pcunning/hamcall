package uls

import (
	"archive/zip"
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestExtract(t *testing.T) {
	archive := func(files map[string]string) []byte {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		for name, content := range files {
			// Stored rather than compressed, so a test can damage the content
			f, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Write([]byte(content)); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	good := archive(map[string]string{"EN.dat": "EN|record", "HS.dat": "HS|record", "counts": ""})

	tests := []struct {
		name    string
		zip     []byte
		wantErr string
	}{
		{"complete", good, ""},
		{"truncated", good[:len(good)/2], "not a valid zip file"},
		{"not a zip", []byte("<html>maintenance</html>"), "not a valid zip file"},
		{"damaged content", bytes.Replace(good, []byte("HS|record"), []byte("HS|recorX"), 1), "checksum error"},
		{"missing file", archive(map[string]string{"EN.dat": "EN|record"}), "has no HS.dat"},
		{"empty file", archive(map[string]string{"EN.dat": "EN|record", "HS.dat": ""}), "is empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.WriteFile("a.zip", tt.zip, 0644); err != nil {
				t.Fatal(err)
			}

			_, err := extract("a.zip", "a", "EN.dat", "HS.dat")
			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want one containing %q", err, tt.wantErr)
			}
		})
	}
}
