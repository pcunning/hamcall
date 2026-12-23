package uls

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/pcunning/hamcall/data"
)

// addHistory sets PastHolders and PastCallsigns.
func addHistory(calls *map[string]data.HamCall, licenses licenseSet) {
	start := time.Now()
	fmt.Print("processing callsign history")

	byCall := make(map[string][]*license)
	byOwner := make(map[string][]*license)
	for _, l := range licenses.byID {
		byCall[l.call] = append(byCall[l.call], l)
		if l.owner != "" {
			byOwner[l.owner] = append(byOwner[l.owner], l)
		}
	}

	for call, id := range licenses.published {
		item, ok := (*calls)[call]
		if !ok || call == "" {
			continue
		}
		l := licenses.byID[id]
		item.PastHolders = pastHolders(l, byCall[call])
		item.PastCallsigns = pastCallsigns(l, byOwner[l.owner], byCall[l.previousCall])
		(*calls)[call] = item
	}

	fmt.Printf(" ... %s\n", time.Since(start).String())
}

// pastHolders lists the holders of a call's other licenses, apart from the
// holder of the published one.
func pastHolders(published *license, sameCall []*license) []data.PastHolder {
	var past []*license
	for _, l := range sameCall {
		if !l.active && l.name != "" && !l.sameHolder(published) {
			past = append(past, l)
		}
	}
	sortByAge(past)

	var holders []data.PastHolder
	for _, l := range past {
		holders = append(holders, data.PastHolder{Name: l.name, Period: l.period()})
	}
	return holders
}

// pastCallsigns lists the other calls the holder of an active license had.
// previous is the licenses of the call the FCC lists as the previous one, which
// may not share an FRN with the published license or may not be on file at all.
func pastCallsigns(published *license, sameOwner, previous []*license) []data.PastCallsign {
	if !published.active {
		return nil
	}

	held := map[string]bool{"": true, published.call: true}
	for _, l := range sameOwner {
		if l.active {
			held[l.call] = true
		}
	}

	var past []*license
	add := func(licenses []*license) {
		for _, l := range licenses {
			if !l.active && !held[l.call] && !slices.Contains(past, l) && l.sameHolder(published) {
				past = append(past, l)
			}
		}
	}
	if published.owner != "" {
		add(sameOwner)
	}
	add(previous)
	sortByAge(past)

	var callsigns []data.PastCallsign
	for _, l := range past {
		callsigns = append(callsigns, data.PastCallsign{Callsign: l.call, Period: l.period()})
		held[l.call] = true
	}
	if !held[published.previousCall] {
		callsigns = append(callsigns, data.PastCallsign{Callsign: published.previousCall})
	}
	return callsigns
}

// sortByAge sorts licenses by when they ended. IDs break ties, so that the
// output, and with it the file's hash, is the same on every run.
func sortByAge(licenses []*license) {
	slices.SortFunc(licenses, func(a, b *license) int {
		return cmp.Or(cmp.Compare(a.end(), b.end()), cmp.Compare(a.id, b.id))
	})
}

// end is when a license stopped being valid. Expired ones are only cancelled
// after a two year grace period, in which they can't be used.
func (l *license) end() date {
	return earliest(l.expired, l.cancelled)
}

// period is when an ended license was valid. The grant date changes on renewal,
// so it is only a fallback for the start.
func (l *license) period() data.Period {
	from, approximate := l.issued, false
	if from == 0 {
		from = earliest(l.grant, l.firstEvent)
		approximate = from != 0
	}
	to := l.end()
	if to != 0 && from > to {
		from, approximate = 0, false
	}
	return data.Period{From: from.String(), FromApproximate: approximate, To: to.String()}
}
