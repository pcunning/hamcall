package geo

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/pcunning/hamcall/data"
	"github.com/pcunning/hamcall/downloader"
)

// minRows is deliberately low: it only needs to rule out empty and error responses.
const minRows = 1000

func Download(wg *sync.WaitGroup, backup *downloader.BackupDownloader) error {
	defer wg.Done()
	fmt.Println("Downloading GEO data")

	err := downloader.FetchWithBackup("ham-stations.csv", os.Getenv("GEO_URL"), "ham-stations.csv", validate, backup)
	if err != nil {
		return fmt.Errorf("GEO: %w", err)
	}
	return nil
}

func validate(path string) error {
	return downloader.ValidateCSV(path, ',', 11, minRows)
}

func Process(calls *map[string]data.HamCall, partialMode bool) {
	start := time.Now()
	fmt.Print("processing GEO")

	f, err := os.Open("ham-stations.csv")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.FieldsPerRecord = -1

	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}

		lat, err := strconv.ParseFloat(record[9], 64)
		if err != nil {
			continue
		}

		lon, err := strconv.ParseFloat(record[10], 64)
		if err != nil {
			continue
		}

		loc := data.Location{
			Latitude:  lat,
			Longitude: lon,
		}

		call := record[0]
		item, c := (*calls)[call]
		if c {
			// Update existing callsign
			item.Location = &loc
			(*calls)[call] = item
		} else if !partialMode {
			// Only create new callsign if not in partial mode
			item = data.HamCall{
				Callsign: call,
				Location: &loc,
			}
			(*calls)[call] = item
		}
		// In partial mode, skip callsigns that don't exist in ULS data
	}
	fmt.Printf(" ... %s\n", time.Since(start).String())
}
