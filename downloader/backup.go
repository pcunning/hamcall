package downloader

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"sync"

	"gopkg.in/kothar/go-backblaze.v0"
)

// BackupDownloader handles backup operations with B2
type BackupDownloader struct {
	bucket *backblaze.Bucket
	prefix string

	mu       sync.Mutex
	restored []string
}

// Restored returns the names of the files that came from the backup, sorted.
func (bd *BackupDownloader) Restored() []string {
	bd.mu.Lock()
	defer bd.mu.Unlock()
	return slices.Sorted(slices.Values(bd.restored))
}

// BackupPrefix derives where backups are stored from GEO_URL, which points at a
// file under a hidden path in the same bucket. Backups go in a folder named after
// that file, so they are as hard to find as it is and can never overwrite it.
func BackupPrefix(geoURL string) (string, error) {
	u, err := url.Parse(geoURL)
	if err != nil {
		// The parse error would include the URL, which is secret
		return "", errors.New("GEO_URL is not a valid URL")
	}
	name := strings.Trim(u.Path, "/")
	// Backblaze's own download URLs have the form /file/<bucket>/<name>
	name = strings.TrimPrefix(name, "file/hamcall/")
	if u.Host == "" || name == "" {
		return "", errors.New("GEO_URL must be set to the URL of a file")
	}
	return name + "-backups", nil
}

// NewBackupDownloader creates a new backup downloader
func NewBackupDownloader(keyID, applicationKey, backupPath string) (*BackupDownloader, error) {
	if keyID == "" || applicationKey == "" || backupPath == "" {
		return nil, fmt.Errorf("backup credentials or path not configured")
	}

	b, err := backblaze.NewB2(backblaze.Credentials{
		KeyID:          keyID,
		ApplicationKey: applicationKey,
	})
	if err != nil {
		return nil, err
	}

	bucket, err := b.Bucket("hamcall")
	if err != nil {
		return nil, err
	}

	return &BackupDownloader{
		bucket: bucket,
		prefix: backupPath,
	}, nil
}

// UploadBackup uploads a file to the backup location
func (bd *BackupDownloader) UploadBackup(localFile, remoteFile string) error {
	file, err := os.Open(localFile)
	if err != nil {
		return err
	}
	defer file.Close()

	backupPath := path.Join(bd.prefix, remoteFile)
	_, err = bd.bucket.UploadFile(backupPath, nil, file)
	return err
}

// DownloadBackup downloads a file from the backup location
func (bd *BackupDownloader) DownloadBackup(remoteFile, localFile string) error {
	backupPath := path.Join(bd.prefix, remoteFile)

	_, reader, err := bd.bucket.DownloadFileByName(backupPath)
	if err != nil {
		// These errors can include the file's path, which must not reach the logs
		return errors.New(strings.ReplaceAll(err.Error(), bd.prefix, "***"))
	}
	defer reader.Close()

	out, err := os.Create(localFile)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, reader)
	return err
}

// FetchWithBackup downloads primaryURL to localFile and checks it with validate. A valid
// file replaces the copy in B2. If the download or validation fails, the copy in
// B2 is restored and validated instead.
//
// An error means there is no usable data, or that the backup could not be
// updated. Callers must not carry on without the source: a missing source
// changes the hash of every callsign it contributes to.
func FetchWithBackup(localFile, primaryURL, backupFile string, validate func(path string) error, backup *BackupDownloader) error {
	err := FetchHttp(localFile, primaryURL)
	if err == nil {
		err = validate(localFile)
	}
	if err == nil {
		if backup == nil {
			return nil
		}
		if err := backup.UploadBackup(localFile, backupFile); err != nil {
			return fmt.Errorf("saving %s to backup: %w", backupFile, err)
		}
		fmt.Printf("Successfully backed up %s to B2\n", backupFile)
		return nil
	}

	if backup == nil {
		return err
	}

	fmt.Printf("Primary download failed for %s: %v\n", localFile, err)
	fmt.Printf("Attempting to download %s from backup...\n", localFile)
	backupErr := backup.DownloadBackup(backupFile, localFile)
	if backupErr == nil {
		backupErr = validate(localFile)
	}
	if backupErr != nil {
		return fmt.Errorf("primary failed: %w; backup failed: %w", err, backupErr)
	}
	backup.mu.Lock()
	backup.restored = append(backup.restored, backupFile)
	backup.mu.Unlock()
	fmt.Printf("Successfully restored %s from backup\n", localFile)
	return nil
}
