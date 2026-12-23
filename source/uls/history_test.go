package uls

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/pcunning/hamcall/data"
)

// testLicense is a license as it appears across the ULS files.
type testLicense struct {
	id, call, status          string
	grant, expired, cancelled string
	issued                    string // LIISS date in the history
	frn, first, mi, last      string
	previous                  string
}

func (l testLicense) name() string { return l.last + ", " + l.first }

func writeLicenses(t *testing.T, dir string, licenses ...testLicense) {
	t.Helper()
	files := make(map[string]string)
	for _, l := range licenses {
		files["HD.dat"] += fmt.Sprintf("HD|%s|||%s|%s|HA|%s|%s|%s", l.id, l.call, l.status, l.grant, l.expired, l.cancelled) + strings.Repeat("|", 40) + "\n"
		files["EN.dat"] += fmt.Sprintf("EN|%s|||%s|L||%s|%s|%s|%s||||||||||||%s|I||||||\n", l.id, l.call, l.name(), l.first, l.mi, l.last, l.frn)
		files["AM.dat"] += fmt.Sprintf("AM|%s|||%s|E||||||||||%s||\n", l.id, l.call, l.previous)
		if l.issued != "" {
			files["HS.dat"] += fmt.Sprintf("HS|%s||%s|%s|LIISS\n", l.id, l.call, l.issued)
		}
		files["HS.dat"] += fmt.Sprintf("HS|%s||%s|%s|LIREN\n", l.id, l.call, l.grant)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(dir+"/"+name, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

// Ann held K1AA and let it expire. Bob had KD1BBB and then took over K1AA.
var (
	annK1AA   = testLicense{id: "1", call: "K1AA", status: "E", grant: "12/15/2010", expired: "01/31/2021", cancelled: "02/01/2023", issued: "01/31/2001", frn: "F1", first: "Ann", last: "Able"}
	bobKD1BBB = testLicense{id: "2", call: "KD1BBB", status: "C", grant: "01/26/2021", expired: "04/04/2031", cancelled: "02/22/2023", issued: "04/04/2001", frn: "F2", first: "Bob", last: "Baker"}
	bobK1AA   = testLicense{id: "3", call: "K1AA", status: "A", grant: "02/22/2023", expired: "02/22/2033", issued: "02/22/2023", frn: "F2", first: "Bob", last: "Baker", previous: "KD1BBB"}

	annHeldK1AA = []data.PastHolder{{Name: "Able, Ann", Period: data.Period{From: "01/31/2001", To: "01/31/2021"}}}
	bobHadCalls = []data.PastCallsign{{Callsign: "KD1BBB", Period: data.Period{From: "04/04/2001", To: "02/22/2023"}}}
)

func TestHistory(t *testing.T) {
	with := func(l testLicense, change func(*testLicense)) testLicense {
		change(&l)
		return l
	}

	tests := []struct {
		name      string
		licenses  []testLicense
		call      string
		holders   []data.PastHolder
		callsigns []data.PastCallsign
	}{
		{"past holder and past call", []testLicense{annK1AA, bobKD1BBB, bobK1AA}, "K1AA", annHeldK1AA, bobHadCalls},
		{"former call doesn't list the newer one", []testLicense{annK1AA, bobKD1BBB, bobK1AA}, "KD1BBB", nil, nil},
		{
			"unknown issue date is approximate",
			[]testLicense{with(annK1AA, func(l *testLicense) { l.issued = "" }), bobK1AA}, "K1AA",
			[]data.PastHolder{{Name: "Able, Ann", Period: data.Period{From: "12/15/2010", FromApproximate: true, To: "01/31/2021"}}},
			[]data.PastCallsign{{Callsign: "KD1BBB"}}, // named by the FCC but not on file
		},
		{
			"start after the end is dropped",
			[]testLicense{with(annK1AA, func(l *testLicense) { l.issued = "05/05/2022" }), with(bobK1AA, func(l *testLicense) { l.previous = "" })}, "K1AA",
			[]data.PastHolder{{Name: "Able, Ann", Period: data.Period{To: "01/31/2021"}}}, nil,
		},
		{
			"same person without an FRN isn't a past holder",
			[]testLicense{{id: "1", call: "K1AA", status: "E", expired: "01/31/1999", first: "BOB", last: "Baker"}, with(bobK1AA, func(l *testLicense) { l.mi = "Q"; l.previous = "" })}, "K1AA",
			nil, nil,
		},
		{
			"different person with the same FRN",
			[]testLicense{with(annK1AA, func(l *testLicense) { l.frn = "F2" }), bobKD1BBB, bobK1AA}, "K1AA",
			annHeldK1AA, bobHadCalls,
		},
		{
			"changed surname with the same FRN",
			[]testLicense{with(bobKD1BBB, func(l *testLicense) { l.last = "Abbott" }), bobK1AA}, "K1AA",
			nil, bobHadCalls,
		},
		{
			"different middle initials are different people",
			[]testLicense{{id: "1", call: "K1AA", status: "E", expired: "01/31/1999", first: "Bob", mi: "X", last: "Baker"}, with(bobK1AA, func(l *testLicense) { l.mi = "Q"; l.previous = "" })}, "K1AA",
			[]data.PastHolder{{Name: "Baker, Bob", Period: data.Period{To: "01/31/1999"}}}, nil,
		},
		{
			"previous call without an FRN is matched by name",
			[]testLicense{with(bobKD1BBB, func(l *testLicense) { l.frn = "" }), bobK1AA}, "K1AA",
			nil, bobHadCalls,
		},
		{
			"other active calls aren't past ones",
			[]testLicense{with(bobKD1BBB, func(l *testLicense) { l.status = "A"; l.cancelled = "" }), bobK1AA}, "K1AA",
			nil, nil,
		},
		{
			"oldest first",
			[]testLicense{
				bobK1AA, bobKD1BBB,
				{id: "9", call: "K1OLD", status: "C", cancelled: "04/04/2001", issued: "03/03/2000", frn: "F2", first: "Bob", last: "Baker"},
			}, "K1AA",
			nil,
			append([]data.PastCallsign{{Callsign: "K1OLD", Period: data.Period{From: "03/03/2000", To: "04/04/2001"}}}, bobHadCalls...),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ULS_MODE", "")
			t.Chdir(t.TempDir())
			writeLicenses(t, "l_amat", tt.licenses...)

			calls := make(map[string]data.HamCall)
			Process(&calls)

			got := calls[tt.call]
			if !reflect.DeepEqual(got.PastHolders, tt.holders) {
				t.Errorf("past holders = %+v, want %+v", got.PastHolders, tt.holders)
			}
			if !reflect.DeepEqual(got.PastCallsigns, tt.callsigns) {
				t.Errorf("past callsigns = %+v, want %+v", got.PastCallsigns, tt.callsigns)
			}
		})
	}
}

func TestPartialModeUsesWeeklyLicenses(t *testing.T) {
	t.Setenv("ULS_MODE", "partial")
	t.Chdir(t.TempDir())
	// The weekly files are from before Bob's change, which is in the daily ones
	before := bobKD1BBB
	before.status, before.cancelled = "A", ""
	writeLicenses(t, weeklyDir, annK1AA, before)
	writeLicenses(t, "l_amat", bobKD1BBB, bobK1AA)

	calls := make(map[string]data.HamCall)
	Process(&calls)

	if len(calls) != 2 {
		t.Errorf("got %d calls, want only the 2 in the daily files", len(calls))
	}
	if got := calls["K1AA"].PastHolders; !reflect.DeepEqual(got, annHeldK1AA) {
		t.Errorf("past holders = %+v, want %+v", got, annHeldK1AA)
	}
	if got := calls["K1AA"].PastCallsigns; !reflect.DeepEqual(got, bobHadCalls) {
		t.Errorf("past callsigns = %+v, want %+v", got, bobHadCalls)
	}
	if got := calls["KD1BBB"].CurrentCallsign; got != "K1AA" {
		t.Errorf("KD1BBB current callsign = %q, want K1AA", got)
	}
}
