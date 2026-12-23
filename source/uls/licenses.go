package uls

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

// weeklyDir holds the weekly license files in partial mode, where l_amat only has
// one day of changes.
const weeklyDir = "l_amat_weekly"

type license struct {
	id           int
	call         string
	active       bool
	owner        string // FRN and applicant type, empty if there is no FRN
	name         string
	person       person
	previousCall string

	grant, expired, cancelled date
	issued                    date // from the license history, often missing
	firstEvent                date // earliest entry in the license history
}

// licenseSet holds every ULS license by its unique system identifier.
//
// A callsign can have several licenses, usually because it was reassigned. Only
// one of them is published, and data from the others must not be mixed into it.
type licenseSet struct {
	byID      map[string]*license
	published map[string]string // callsign to license ID
}

func newLicenseSet() licenseSet {
	return licenseSet{
		byID:      make(map[string]*license),
		published: make(map[string]string),
	}
}

// loadLicenses reads all licenses. In partial mode that is the weekly files with
// the daily changes on top. The set is empty if there are no files.
func loadLicenses() licenseSet {
	start := time.Now()
	fmt.Print("processing licenses")

	set := newLicenseSet()
	base := "l_amat"
	if os.Getenv("ULS_MODE") == "partial" {
		base = weeklyDir
	}
	if _, err := os.Stat(base + "/HD.dat"); errors.Is(err, fs.ErrNotExist) {
		return set
	}
	if err := set.addDir(base, true); err != nil {
		log.Fatalf("Error reading ULS licenses: %v", err)
	}
	if base == weeklyDir {
		if err := set.addDir("l_amat", false); err != nil {
			log.Fatalf("Error reading daily ULS licenses: %v", err)
		}
	}
	set.choosePublished()

	fmt.Printf(" ... %s\n", time.Since(start).String())
	return set
}

// addDir adds the licenses in dir. Unless complete is set, files may be missing.
func (s licenseSet) addDir(dir string, complete bool) error {
	var readers [4]io.Reader
	for i, name := range []string{"HD.dat", "EN.dat", "AM.dat", "HS.dat"} {
		f, err := os.Open(dir + "/" + name)
		if errors.Is(err, fs.ErrNotExist) && !complete {
			readers[i] = strings.NewReader("")
			continue
		}
		if err != nil {
			return err
		}
		defer f.Close()
		readers[i] = f
	}
	return s.add(readers[0], readers[1], readers[2], readers[3])
}

// add reads the HD, EN, AM and HS files. Records replace earlier ones for the
// same license, except that history accumulates.
func (s licenseSet) add(hd, en, am, hs io.Reader) error {
	err := eachRecord(hd, 10, func(record []string) {
		id, err := strconv.Atoi(record[1])
		if err != nil {
			return
		}
		l, ok := s.byID[record[1]]
		if !ok {
			l = &license{id: id}
			s.byID[strings.Clone(record[1])] = l
		}
		l.call = strings.Clone(record[4])
		l.active = record[5] == "A"
		l.grant = parseDate(record[7])
		l.expired = parseDate(record[8])
		l.cancelled = parseDate(record[9])
	})
	if err != nil {
		return err
	}

	err = eachRecord(en, 24, func(record []string) {
		if l, ok := s.byID[record[1]]; ok {
			l.owner = ""
			if record[22] != "" {
				l.owner = record[22] + "|" + record[23]
			}
			l.name = strings.Clone(record[7])
			l.person = newPerson(record[7], record[8], record[9], record[10], record[11])
		}
	})
	if err != nil {
		return err
	}

	err = eachRecord(am, 16, func(record []string) {
		if l, ok := s.byID[record[1]]; ok {
			l.previousCall = strings.Clone(strings.TrimSpace(record[15]))
		}
	})
	if err != nil {
		return err
	}

	return eachRecord(hs, 6, func(record []string) {
		if l, ok := s.byID[record[1]]; ok {
			day := parseDate(record[4])
			l.firstEvent = earliest(l.firstEvent, day)
			if strings.TrimSpace(record[5]) == "LIISS" {
				l.issued = earliest(l.issued, day)
			}
		}
	})
}

// choosePublished picks the license to publish for each callsign: the active one,
// or the newest if none are active.
func (s licenseSet) choosePublished() {
	for id, l := range s.byID {
		if best, ok := s.published[l.call]; !ok || l.preferredTo(s.byID[best]) {
			s.published[l.call] = id
		}
	}
}

// preferredTo reports whether l should be published instead of other. IDs are
// assigned in order, so a higher one is a newer license.
func (l *license) preferredTo(other *license) bool {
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

// person is a licensee's name, normalized for comparison. For clubs and other
// organizations only last is set, to the full name.
type person struct {
	first, mi, last, suffix string
}

func newPerson(entity, first, mi, last, suffix string) person {
	normalize := func(s string) string { return strings.Clone(strings.ToUpper(strings.TrimSpace(s))) }
	if strings.TrimSpace(last) == "" {
		return person{last: normalize(entity)}
	}
	return person{normalize(first), normalize(mi), normalize(last), normalize(suffix)}
}

// samePerson compares names. Middle initials only count when both are known.
func (p person) samePerson(other person) bool {
	if p.last == "" || p.first != other.first || p.last != other.last || p.suffix != other.suffix {
		return false
	}
	return p.mi == other.mi || p.mi == "" || other.mi == ""
}

// sameHolder reports whether two licenses belong to the same licensee. Older
// licenses often have no FRN, and some people have more than one, so a matching
// name is enough. Some reassigned licenses have the new holder's FRN next to the
// old holder's name, so an FRN isn't trusted if both first and last names differ.
func (l *license) sameHolder(other *license) bool {
	a, b := l.person, other.person
	if a.first != "" && b.first != "" && a.first != b.first && a.last != b.last {
		return false
	}
	return l.owner != "" && l.owner == other.owner || l.person.samePerson(other.person)
}

// date is a day as YYYYMMDD, so that dates sort. Zero is unknown.
type date int32

func parseDate(s string) date {
	t, err := time.Parse("01/02/2006", s)
	if err != nil {
		return 0
	}
	return date(t.Year()*10000 + int(t.Month())*100 + t.Day())
}

func (d date) String() string {
	if d == 0 {
		return ""
	}
	return fmt.Sprintf("%02d/%02d/%04d", d/100%100, d%100, d/10000)
}

// earliest returns the earliest known date, or zero if none are known.
func earliest(dates ...date) date {
	var first date
	for _, d := range dates {
		if d != 0 && (first == 0 || d < first) {
			first = d
		}
	}
	return first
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
