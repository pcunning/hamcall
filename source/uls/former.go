package uls

import (
	"fmt"
	"time"

	"github.com/pcunning/hamcall/data"
)

// markFormerCalls sets CurrentCallsign on calls whose last holder has moved to
// another call, for example after a vanity change.
func markFormerCalls(calls *map[string]data.HamCall, licenses licenseSet) {
	start := time.Now()
	fmt.Print("processing former calls")

	former := licenses.formerCalls()
	for call, current := range former {
		if item, ok := (*calls)[call]; ok {
			item.CurrentCallsign = current
			(*calls)[call] = item
		}
	}

	fmt.Printf(" ... %s (%d found)\n", time.Since(start).String(), len(former))
}

// formerCalls maps each former call to its last holder's current call.
//
// A call is former if none of its licenses are active, so calls that have been
// reassigned are left alone. Its holder must have exactly one active call of the
// same applicant type (individual, club, ...). With several, as clubs often
// have, there is no telling which one replaced it.
func (s licenseSet) formerCalls() map[string]string {
	current := make(map[string]string) // owner to active call, empty if ambiguous
	for _, l := range s.byID {
		if !l.active || l.owner == "" {
			continue
		}
		if call, ok := current[l.owner]; ok && call != l.call {
			current[l.owner] = ""
		} else {
			current[l.owner] = l.call
		}
	}

	former := make(map[string]string)
	for call, id := range s.published {
		// The published license is only inactive if all of the call's licenses are
		l := s.byID[id]
		if call == "" || l.active || l.owner == "" {
			continue
		}
		if c := current[l.owner]; c != "" && l.sameHolder(s.byID[s.published[c]]) {
			former[call] = c
		}
	}
	return former
}
