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
	return fmt.Sprintf("HD|%s|||%s|%s|HA|01/01/2020", id, call, status) + strings.Repeat("|", 40) + "\n"
}

func enLine(id, call, frn, applicantType string) string {
	return fmt.Sprintf("EN|%s|||%s|L|||||||||||||||||%s|%s||||||\n", id, call, frn, applicantType)
}

func TestFindFormerCalls(t *testing.T) {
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
				got, err := findFormerCalls(strings.NewReader(hd.String()), strings.NewReader(en.String()))
				if err != nil {
					t.Fatal(err)
				}
				if !maps.Equal(got, tt.want) {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestProcessMarksFormerCalls(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("l_amat", 0755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"HD.dat": hdLine("1", "KO4JZT", "C") + hdLine("2", "WW0CJ", "A"),
		"EN.dat": enLine("1", "KO4JZT", "F1", "I") + enLine("2", "WW0CJ", "F1", "I"),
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
}
