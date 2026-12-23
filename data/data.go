package data

type HamCall struct {
	Callsign   string    `json:"callsign"`
	Name       string    `json:"name"`
	FirstName  string    `json:"first_name"`
	Mi         string    `json:"mi,omitempty"`
	LastName   string    `json:"last_name"`
	Class      string    `json:"class"`
	Address    string    `json:"address,omitempty"`
	City       string    `json:"city,omitempty"`
	State      string    `json:"state,omitempty"`
	Zip        string    `json:"zip,omitempty"`
	PoBox      string    `json:"po_box,omitempty"`
	Grant      string    `json:"grant,omitempty"`
	Effective  string    `json:"effective,omitempty"`
	Expiration string    `json:"expiration,omitempty"`
	FRN        string    `json:"frn,omitempty"`
	FileNumber string    `json:"file_number,omitempty"`
	LOTW       string    `json:"last_lotw,omitempty"`
	LicenseKey string    `json:"license_key,omitempty"`
	DMRID      []int     `json:"dmr_id,omitempty"`
	Location   *Location `json:"location,omitempty"`

	// CurrentCallsign is set only on former calls, to the call that replaced them.
	CurrentCallsign string `json:"current_callsign,omitempty"`

	// PastHolders lists others who held this call, oldest first.
	PastHolders []PastHolder `json:"past_holders,omitempty"`
	// PastCallsigns lists other calls the current holder had, oldest first.
	PastCallsigns []PastCallsign `json:"past_callsigns,omitempty"`
}

type Location struct {
	Latitude  float64 `json:"lat,omitempty"`
	Longitude float64 `json:"lon,omitempty"`
}

type PastHolder struct {
	Name string `json:"name"`
	Period
}

type PastCallsign struct {
	Callsign string `json:"callsign"`
	Period
}

// Period is when a license was valid, as MM/DD/YYYY dates. Either may be missing.
type Period struct {
	From string `json:"from,omitempty"`
	// FromApproximate is set when the issue date isn't on record. From is then the
	// earliest known date, and the license may be older.
	FromApproximate bool   `json:"from_approximate,omitempty"`
	To              string `json:"to,omitempty"`
}
