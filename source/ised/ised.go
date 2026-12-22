package ised

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/pcunning/hamcall/data"
	"github.com/pcunning/hamcall/downloader"
)

const dataFile = "ised_data/amateur_delim.txt"

// minRows is roughly half of the ~92,000 rows published in December 2026.
const minRows = 40000

func Download(wg *sync.WaitGroup, backup *downloader.BackupDownloader) (string, error) {
	defer wg.Done()
	fmt.Println("Downloading ISED (Canada) data")

	err := downloader.FetchWithBackup("ised.zip", "https://apc-cap.ic.gc.ca/datafiles/amateur_delim.zip", "ised.zip", validate, backup)
	if err != nil {
		return "", fmt.Errorf("ISED: %w", err)
	}

	return dataFile, nil
}

// validate unzips the archive and checks the data file inside it.
func validate(path string) error {
	// Remove any earlier copy so it can't stand in for one missing from the archive.
	if err := os.Remove(dataFile); err != nil && !os.IsNotExist(err) {
		return err
	}
	if _, err := downloader.Unzip(path, "ised_data"); err != nil {
		return fmt.Errorf("unzipping: %w", err)
	}
	return validateData(dataFile)
}

// validateData splits lines the way ProcessLine does, which reads 12 columns.
func validateData(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	rows := 0
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		rows++
		if n := strings.Count(scanner.Text(), ";") + 1; n < 12 {
			return fmt.Errorf("row %d has %d fields, expected at least 12", rows, n)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if rows < minRows {
		return fmt.Errorf("only %d rows, expected at least %d", rows, minRows)
	}
	return nil
}

func ProcessLine(line string) data.HamCall {
	columns := strings.Split(line, ";")
	var item data.HamCall
	if columns[0] != "callsign" {
		var class string
		switch {
		case columns[7] != "" && columns[11] == "":
			class = "Basic"
		case columns[11] != "" && columns[10] == "":
			class = "Basic with Honors"
		case columns[10] != "":
			class = "Advanced"
		default:
			class = "Unknown"
		}
		if columns[9] != "" || columns[8] != "" {
			class += " (w/ Morse)"
		}
		name := columns[1] + " " + columns[2]
		item = data.HamCall{
			Callsign:  columns[0],
			Name:      name,
			FirstName: columns[1],
			LastName:  columns[2],
			Address:   columns[3],
			City:      columns[4],
			State:     columns[5],
			Zip:       columns[6],
			Class:     class,
		}
	}
	return item
}

func Process(calls *map[string]data.HamCall, path string) {
	start := time.Now()
	fmt.Print("processing ISED data")

	// Step 2: Open the new file.
	f, err := os.Open(path)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)

	var line string
	var call data.HamCall

	// Step 3: Process Each Line.
	for scanner.Scan() {
		line = scanner.Text()
		call = ProcessLine(line)
		(*calls)[call.Callsign] = call
	}

	fmt.Printf(" ... %s\n", time.Since(start).String())
}
