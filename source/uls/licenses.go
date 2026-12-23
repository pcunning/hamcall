package uls

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

type license struct {
	id     int
	call   string
	owner  string // FRN and applicant type, empty if there is no FRN
	active bool
}

// licenseSet holds every ULS license by its unique system identifier.
//
// A callsign can have several licenses, usually because it was reassigned. Only
// one of them is published, and data from the others must not be mixed into it.
type licenseSet struct {
	byID      map[string]license
	published map[string]string // callsign to license ID
}

// loadLicenses reads the licenses from l_amat. The set is empty if the files are missing.
func loadLicenses() licenseSet {
	start := time.Now()
	fmt.Print("processing licenses")

	hd, err := os.Open("l_amat/HD.dat")
	if err != nil {
		return licenseSet{}
	}
	defer hd.Close()

	en, err := os.Open("l_amat/EN.dat")
	if err != nil {
		return licenseSet{}
	}
	defer en.Close()

	licenses, err := readLicenses(hd, en)
	if err != nil {
		log.Fatalf("Error reading ULS licenses: %v", err)
	}

	fmt.Printf(" ... %s\n", time.Since(start).String())
	return licenses
}

// readLicenses reads the licenses and picks the one to publish for each callsign:
// the active one, or the newest if none are active.
func readLicenses(hd, en io.Reader) (licenseSet, error) {
	set := licenseSet{
		byID:      make(map[string]license),
		published: make(map[string]string),
	}

	err := eachRecord(hd, 6, func(record []string) {
		id, err := strconv.Atoi(record[1])
		if err != nil {
			return
		}
		set.byID[strings.Clone(record[1])] = license{
			id:     id,
			call:   strings.Clone(record[4]),
			active: record[5] == "A",
		}
	})
	if err != nil {
		return set, err
	}

	err = eachRecord(en, 24, func(record []string) {
		if l, ok := set.byID[record[1]]; ok {
			l.owner = ""
			if record[22] != "" {
				l.owner = record[22] + "|" + record[23]
			}
			set.byID[record[1]] = l
		}
	})
	if err != nil {
		return set, err
	}

	for id, l := range set.byID {
		if best, ok := set.published[l.call]; !ok || l.preferredTo(set.byID[best]) {
			set.published[l.call] = id
		}
	}
	return set, nil
}

// preferredTo reports whether l should be published instead of other. IDs are
// assigned in order, so a higher one is a newer license.
func (l license) preferredTo(other license) bool {
	if l.active != other.active {
		return l.active
	}
	return l.id > other.id
}

// skip reports whether a record belongs to a license that isn't the one
// published for its callsign.
func (s licenseSet) skip(id, call string) bool {
	published, ok := s.published[call]
	return ok && published != id
}

// eachRecord calls fn for every ULS record with at least minFields fields.
func eachRecord(r io.Reader, minFields int, fn func(record []string)) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 1024*1024)
	for scanner.Scan() {
		if record := strings.Split(scanner.Text(), "|"); len(record) >= minFields {
			fn(record)
		}
	}
	return scanner.Err()
}
