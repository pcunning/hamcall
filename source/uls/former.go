package uls

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/pcunning/hamcall/data"
)

// MarkFormerCalls sets CurrentCallsign on calls whose last holder has moved to
// another call, for example after a vanity change.
func MarkFormerCalls(calls *map[string]data.HamCall) {
	start := time.Now()
	fmt.Print("processing former calls")

	hd, err := os.Open("l_amat/HD.dat")
	if err != nil {
		return
	}
	defer hd.Close()

	en, err := os.Open("l_amat/EN.dat")
	if err != nil {
		return
	}
	defer en.Close()

	former, err := findFormerCalls(hd, en)
	if err != nil {
		fmt.Printf("Error: %s\n", err.Error())
		return
	}
	for call, current := range former {
		if item, ok := (*calls)[call]; ok {
			item.CurrentCallsign = current
			(*calls)[call] = item
		}
	}

	fmt.Printf(" ... %s (%d found)\n", time.Since(start).String(), len(former))
}

type license struct {
	call   string
	owner  string // FRN and applicant type, empty if there is no FRN
	active bool
}

// findFormerCalls maps each former call to its last holder's current call.
//
// A call is former if none of its licenses are active, so calls that have been
// reassigned are left alone. Its holder must have exactly one active call of the
// same applicant type (individual, club, ...). With several, as clubs often
// have, there is no telling which one replaced it.
func findFormerCalls(hd, en io.Reader) (map[string]string, error) {
	licenses := make(map[string]license)

	err := eachRecord(hd, 6, func(record []string) {
		licenses[strings.Clone(record[1])] = license{
			call:   strings.Clone(record[4]),
			active: record[5] == "A",
		}
	})
	if err != nil {
		return nil, err
	}

	// As in ProcessEN, the last record for a call is the one that is published
	lastOwner := make(map[string]string)
	err = eachRecord(en, 24, func(record []string) {
		owner := ""
		if record[22] != "" {
			owner = record[22] + "|" + record[23]
		}
		lastOwner[strings.Clone(record[4])] = owner
		if l, ok := licenses[record[1]]; ok {
			l.owner = owner
			licenses[record[1]] = l
		}
	})
	if err != nil {
		return nil, err
	}

	active := make(map[string]bool)
	current := make(map[string]string) // owner to active call, empty if ambiguous
	for _, l := range licenses {
		if !l.active {
			continue
		}
		active[l.call] = true
		if l.owner == "" {
			continue
		}
		if call, ok := current[l.owner]; ok && call != l.call {
			current[l.owner] = ""
		} else {
			current[l.owner] = l.call
		}
	}

	former := make(map[string]string)
	for call, owner := range lastOwner {
		if call == "" || owner == "" || active[call] {
			continue
		}
		if c := current[owner]; c != "" {
			former[call] = c
		}
	}
	return former, nil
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
