package domain

import (
	"fmt"
	"time"
)

// VersionRef is an opaque handle to one revision of the data repository.
// Adapters create it from an internal reference (a commit id); the value is
// intentionally not printable so it never leaks into output.
type VersionRef struct{ raw string }

// NewVersionRef wraps an adapter-internal reference.
func NewVersionRef(raw string) VersionRef { return VersionRef{raw: raw} }

// Internal returns the wrapped reference. Only adapters that created the
// value should call it.
func (v VersionRef) Internal() string { return v.raw }

// IsZero reports whether the ref is empty.
func (v VersionRef) IsZero() bool { return v.raw == "" }

// String hides the internal reference.
func (v VersionRef) String() string { return "VersionRef(redacted)" }

// GoString hides the internal reference from %#v.
func (v VersionRef) GoString() string { return v.String() }

// Format hides the internal reference from every fmt verb (including %+v
// on structs that embed it).
func (v VersionRef) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(v.String())) }

// MarshalText hides the internal reference from JSON and other encoders.
func (v VersionRef) MarshalText() ([]byte, error) { return []byte(v.String()), nil }

// PointKind selects which revision a command reads.
type PointKind int

const (
	PointMain     PointKind = iota // main head (施行済み最新)
	PointUpcoming                  // origin/upcoming head (未施行を含む)
	PointAt                        // in force at a date
)

// PointInTime is the time selector of a command (DESIGN.md 3.3).
type PointInTime struct {
	Kind PointKind
	Date time.Time // valid when Kind == PointAt (date only, JST)
}

// Main is the default point in time.
func Main() PointInTime { return PointInTime{Kind: PointMain} }

// Upcoming selects origin/upcoming.
func Upcoming() PointInTime { return PointInTime{Kind: PointUpcoming} }

// JST is the time zone of enforcement dates.
var JST = time.FixedZone("JST", 9*60*60)

// At parses a YYYY-MM-DD date in JST.
func At(date string) (PointInTime, error) {
	t, err := time.ParseInLocation("2006-01-02", date, JST)
	if err != nil {
		return PointInTime{}, fmt.Errorf("invalid date %q: want YYYY-MM-DD", date)
	}
	return PointInTime{Kind: PointAt, Date: t}, nil
}

// Ref renders the selector as used in the JSON envelope: main, upcoming, at:YYYY-MM-DD.
func (p PointInTime) Ref() string {
	switch p.Kind {
	case PointUpcoming:
		return "upcoming"
	case PointAt:
		return "at:" + p.Date.Format("2006-01-02")
	default:
		return "main"
	}
}

// EpochFloor is the commit date upstream uses for revisions enforced before
// 1970; the real date lives in the Enforced trailer.
var EpochFloor = time.Date(1970, 1, 2, 0, 0, 0, 0, JST)

// NeedsTrailerScan reports whether resolving this point must scan Enforced
// trailers because commit dates are clamped at EpochFloor.
func (p PointInTime) NeedsTrailerScan() bool {
	return p.Kind == PointAt && p.Date.Before(EpochFloor)
}

// EnforcedStatus classifies the Enforced trailer value.
type EnforcedStatus int

const (
	EnforcedDate         EnforcedStatus = iota // a concrete YYYY-MM-DD
	EnforcedUndetermined                       // "undetermined"
	EnforcedUnknown                            // "unknown" or missing
)

// Enforced is an enforcement date that may be undetermined or unknown.
type Enforced struct {
	Status EnforcedStatus
	Date   string // YYYY-MM-DD when Status == EnforcedDate
}

// ParseEnforced parses an Enforced trailer value.
func ParseEnforced(s string) Enforced {
	switch s {
	case "undetermined":
		return Enforced{Status: EnforcedUndetermined}
	case "", "unknown":
		return Enforced{Status: EnforcedUnknown}
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return Enforced{Status: EnforcedUnknown}
	}
	return Enforced{Status: EnforcedDate, Date: s}
}

func (e Enforced) String() string {
	switch e.Status {
	case EnforcedDate:
		return e.Date
	case EnforcedUndetermined:
		return "undetermined"
	default:
		return "unknown"
	}
}

// Version describes the revision a document was read from.
type Version struct {
	Ref        VersionRef
	Point      PointInTime
	Enforced   Enforced
	Amendment  AmendmentRef
	RevisionID string
	Upcoming   bool // true when not yet in force (only on origin/upcoming)
}
