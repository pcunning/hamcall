package uls

import (
	"fmt"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/pcunning/hamcall/data"
)

func hdLine(id, call, status string) string {
	return fmt.Sprintf("HD|%s|||%s|%s|HA|grant%s", id, call, status, id) + strings.Repeat("|", 40) + "\n"
}

func enLine(id, call, frn, applicantType string) string {
	return fmt.Sprintf("EN|%s|||%s|L|||||||||||||||||%s|%s||||||\n", id, call, frn, applicantType)
}

func TestFormerCalls(t *testing.T) {
	type lic struct{ id, call, status, frn, applicantType string }
	tests := []struct {
		name     string
		licenses []lic
		want     map[string]string
	}{
		{"vanity change", []lic{{"1", "KO4JZT", "C", "F1", "I"}, {"2", "WW0CJ", "A", "F1", "I"}}, map[string]string{"KO4JZT": "WW0CJ"}},
		{"chain points at the latest call", []lic{{"1", "K1AAA", "C", "F1", "I"}, {"2", "K1BB", "C", "F1", "I"}, {"3", "K1C", "A", "F1", "I"}}, map[string]string{"K1AAA": "K1C", "K1BB": "K1C"}},
		{"reassigned to someone else", []lic{{"1", "K1AA", "C", "F1", "I"}, {"2", "K1BB", "A", "F1", "I"}, {"3", "K1AA", "A", "F2", "I"}}, nil},
		{"active license listed before an inactive one", []lic{{"1", "K1AA", "A", "F1", "I"}, {"2", "K1BB", "A", "F2", "I"}, {"3", "K1AA", "C", "F2", "I"}}, nil},
		{"last holder has no active call", []lic{{"1", "K1AA", "C", "F1", "I"}, {"2", "K1BB", "E", "F1", "I"}}, nil},
		{"several active calls", []lic{{"1", "K1AA", "C", "F1", "B"}, {"2", "K1BB", "A", "F1", "B"}, {"3", "K1CC", "A", "F1", "B"}, {"4", "K1DD", "A", "F1", "B"}}, nil},
		{"club and individual sharing an FRN", []lic{{"1", "K1AA", "C", "F1", "B"}, {"2", "K1BB", "A", "F1", "I"}}, nil},
		{"no FRN", []lic{{"1", "K1AA", "C", "", "I"}, {"2", "K1BB", "A", "", "I"}}, nil},
		{"later record updates an earlier one", []lic{{"1", "K1AA", "A", "F1", "I"}, {"1", "K1AA", "C", "F1", "I"}, {"2", "K1BB", "A", "F1", "I"}}, map[string]string{"K1AA": "K1BB"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var hd, en strings.Builder
			for _, l := range tt.licenses {
				hd.WriteString(hdLine(l.id, l.call, l.status))
				en.WriteString(enLine(l.id, l.call, l.frn, l.applicantType))
			}
			// Map iteration order varies, so repeat to catch unstable results
			for range 20 {
				licenses := newLicenseSet()
				if err := licenses.add(strings.NewReader(hd.String()), strings.NewReader(en.String()), strings.NewReader(""), strings.NewReader("")); err != nil {
					t.Fatal(err)
				}
				licenses.choosePublished()
				got := licenses.formerCalls()
				if !maps.Equal(got, tt.want) {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}

// amLine puts the license ID in the class field, to show which one was used.
func amLine(id, call string) string {
	return fmt.Sprintf("AM|%s|||%s|class%s||||||||||||\n", id, call, id)
}

func TestProcess(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("l_amat", 0755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"HD.dat": hdLine("1", "KO4JZT", "C") + hdLine("2", "WW0CJ", "A") +
			hdLine("11", "K1AA", "A") + hdLine("10", "K1AA", "E") +
			hdLine("9", "K1BB", "E") + hdLine("10000", "K1BB", "C") + hdLine("20", "K1BB", "E"),
		"EN.dat": enLine("1", "KO4JZT", "F1", "I") + enLine("2", "WW0CJ", "F1", "I") +
			enLine("11", "K1AA", "F11", "I") + enLine("10", "K1AA", "F10", "I") +
			enLine("10000", "K1BB", "F10000", "I") + enLine("9", "K1BB", "F9", "I") + enLine("20", "K1BB", "F20", "I"),
		"HS.dat": "",
		"AM.dat": amLine("11", "K1AA") + amLine("10", "K1AA") +
			amLine("9", "K1BB") + amLine("10000", "K1BB") + amLine("20", "K1BB"),
	} {
		if err := os.WriteFile("l_amat/"+name, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	calls := make(map[string]data.HamCall)
	Process(&calls)

	if got := calls["KO4JZT"]; got.Callsign != "KO4JZT" || got.CurrentCallsign != "WW0CJ" {
		t.Errorf("KO4JZT = %+v, want its own callsign and current callsign WW0CJ", got)
	}
	if got := calls["WW0CJ"].CurrentCallsign; got != "" {
		t.Errorf("WW0CJ has current callsign %q, want none", got)
	}

	// All fields must come from one license, wherever its records are in the files
	for call, id := range map[string]string{
		"K1AA": "11",    // active, listed before an expired one
		"K1BB": "10000", // none active, so the newest
	} {
		got := calls[call]
		if got.LicenseKey != id || got.FRN != "F"+id || got.Class != "class"+id || got.Grant != "grant"+id {
			t.Errorf("%s = %+v, want everything from license %s", call, got, id)
		}
	}
}
