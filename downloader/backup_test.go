package downloader

import (
	"bytes"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	goodData  = "W1AW,2026-12-01,00:00:00\n"
	newerData = "W1AW,2026-12-08,00:00:00\n"
)

// fakeNet stands in for both the primary source and the B2 API.
type fakeNet struct {
	status    int // status the source returns; 0 means connection refused
	body      string
	uploadErr bool
	files     map[string]string
}

func (f *fakeNet) RoundTrip(r *http.Request) (*http.Response, error) {
	respond := func(status int, body string) (*http.Response, error) {
		return &http.Response{
			StatusCode:    status,
			Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Header:        http.Header{"Content-Length": {fmt.Sprint(len(body))}},
			Body:          io.NopCloser(strings.NewReader(body)),
			ContentLength: int64(len(body)),
			Request:       r,
		}, nil
	}

	p := r.URL.Path
	switch {
	case r.URL.Host == "source.test":
		if f.status == 0 {
			return nil, errors.New("connection refused")
		}
		return respond(f.status, f.body)
	case strings.HasSuffix(p, "b2_authorize_account"):
		return respond(200, `{"accountId":"a","authorizationToken":"t","apiUrl":"https://b2.test","downloadUrl":"https://b2.test"}`)
	case strings.HasSuffix(p, "b2_list_buckets"):
		return respond(200, `{"buckets":[{"bucketId":"b","accountId":"a","bucketName":"hamcall","bucketType":"allPublic"}]}`)
	case strings.HasSuffix(p, "b2_get_upload_url"):
		return respond(200, `{"bucketId":"b","uploadUrl":"https://b2.test/upload","authorizationToken":"t"}`)
	case p == "/upload":
		if f.uploadErr {
			return nil, errors.New("upload refused")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		name, err := url.QueryUnescape(r.Header.Get("X-Bz-File-Name"))
		if err != nil {
			return nil, err
		}
		f.files[name] = string(body)
		return respond(200, fmt.Sprintf(`{"fileId":"x","fileName":%q,"contentSha1":"%x"}`, name, sha1.Sum(body)))
	case strings.HasPrefix(p, "/file/hamcall/"):
		if body, ok := f.files[strings.TrimPrefix(p, "/file/hamcall/")]; ok {
			return respond(200, body)
		}
		return respond(404, fmt.Sprintf(`{"code":"not_found","message":"no file %s","status":404}`, p))
	}
	return nil, fmt.Errorf("unexpected request to %s", r.URL)
}

func TestFetchWithBackup(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		stored     string // backup before the fetch
		uploadErr  bool
		noBackup   bool
		wantErr    bool
		wantLocal  string
		wantStored string
	}{
		{name: "success updates backup", status: 200, body: newerData, stored: goodData, wantLocal: newerData, wantStored: newerData},
		{name: "connection refused", stored: goodData, wantLocal: goodData, wantStored: goodData},
		{name: "503 page", status: 503, body: "<html>maintenance</html>", stored: goodData, wantLocal: goodData, wantStored: goodData},
		{name: "200 error page", status: 200, body: "<html>maintenance</html>", stored: goodData, wantLocal: goodData, wantStored: goodData},
		{name: "200 empty file", status: 200, stored: goodData, wantLocal: goodData, wantStored: goodData},
		{name: "no backup stored", status: 503, wantErr: true},
		{name: "bad backup stored", status: 503, stored: "<html>", wantErr: true, wantStored: "<html>"},
		{name: "upload fails", status: 200, body: newerData, stored: goodData, uploadErr: true, wantErr: true, wantStored: goodData},
		{name: "backups disabled, success", status: 200, body: goodData, noBackup: true, wantLocal: goodData},
		{name: "backups disabled, failure", status: 503, noBackup: true, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeNet{status: tt.status, body: tt.body, uploadErr: tt.uploadErr, files: map[string]string{}}
			if tt.stored != "" {
				f.files["backups/lotw.csv"] = tt.stored
			}
			original := http.DefaultTransport
			http.DefaultTransport = f
			defer func() { http.DefaultTransport = original }()

			var backup *BackupDownloader
			if !tt.noBackup {
				var err error
				if backup, err = NewBackupDownloader("id", "key", "backups"); err != nil {
					t.Fatal(err)
				}
			}

			local := filepath.Join(t.TempDir(), "lotw.csv")
			validate := func(path string) error { return ValidateCSV(path, ',', 3, 1) }
			err := FetchWithBackup(local, "https://source.test/lotw.csv", "lotw.csv", validate, backup)

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil && strings.Contains(err.Error(), "backups/") {
				t.Errorf("error exposes the backup path: %v", err)
			}
			if !tt.wantErr {
				got, err := os.ReadFile(local)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, []byte(tt.wantLocal)) {
					t.Errorf("local file = %q, want %q", got, tt.wantLocal)
				}
			}
			if backup != nil {
				// Only a successful fetch that didn't use the source counts as restored
				want := !tt.wantErr && tt.wantLocal == tt.stored
				if got := len(backup.Restored()) == 1; got != want {
					t.Errorf("Restored() = %v, want restored %v", backup.Restored(), want)
				}
			}
			if got := f.files["backups/lotw.csv"]; got != tt.wantStored {
				t.Errorf("stored backup = %q, want %q", got, tt.wantStored)
			}
		})
	}
}

func TestBackupPrefix(t *testing.T) {
	tests := []struct {
		geoURL  string
		want    string
		wantErr bool
	}{
		{"https://example.test/hidden/geo.csv", "hidden/geo.csv-backups", false},
		{"https://f000.backblazeb2.com/file/hamcall/hidden/geo.csv", "hidden/geo.csv-backups", false},
		{"https://example.test/hidden.csv", "hidden.csv-backups", false},
		{"https://example.test/", "", true},
		{"", "", true},
		{"://hidden", "", true},
	}
	for _, tt := range tests {
		got, err := BackupPrefix(tt.geoURL)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("BackupPrefix(%q) = %q, %v", tt.geoURL, got, err)
		}
	}
}

func TestNewBackupDownloaderRequiresConfig(t *testing.T) {
	if _, err := NewBackupDownloader("", "", "path"); err == nil {
		t.Error("expected an error without credentials")
	}
	if _, err := NewBackupDownloader("id", "key", ""); err == nil {
		t.Error("expected an error without a path")
	}
}

func TestValidateCSV(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		wantErr bool
	}{
		{"valid", "a,b,c\nd,e,f\n", false},
		{"empty", "", true},
		{"too few rows", "a,b,c\n", true},
		{"short row", "a,b,c\nd,e\n", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "data.csv")
			if err := os.WriteFile(path, []byte(tt.data), 0644); err != nil {
				t.Fatal(err)
			}
			if err := ValidateCSV(path, ',', 3, 2); (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
