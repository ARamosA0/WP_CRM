package domain

import (
	"slices"
	"sync"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

// Clock is a time of day in minutes since midnight, from 0 (00:00) to 1440
// (24:00).
type Clock int

const (
	// endOfDay is 24:00, the latest close of an interval.
	endOfDay Clock = 24 * 60
	// maxIntervalsPerDay caps the opening intervals of one day.
	maxIntervalsPerDay = 3
)

// ParseClock parses a time of day written as "HH:MM" (two digits each), from
// "00:00" to "24:00". Any other input is organization.hours_invalid.
func ParseClock(s string) (Clock, error) {
	if len(s) != 5 || s[2] != ':' || !isDigit(s[0]) || !isDigit(s[1]) || !isDigit(s[3]) || !isDigit(s[4]) {
		return 0, errHoursInvalid("La hora debe tener la forma HH:MM.")
	}
	hh := int(s[0]-'0')*10 + int(s[1]-'0')
	mm := int(s[3]-'0')*10 + int(s[4]-'0')
	c := Clock(hh*60 + mm)
	if mm > 59 || c > endOfDay {
		return 0, errHoursInvalid("La hora debe estar entre 00:00 y 24:00.")
	}
	return c, nil
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// Interval is the half-open range [Open, Close) of a day in which the
// business is open.
type Interval struct{ Open, Close Clock }

// BusinessHours are the opening intervals of each weekday. A missing or empty
// day is closed.
type BusinessHours map[time.Weekday][]Interval

// Validate checks every day: each interval has 0 <= Open < Close <= 1440
// (organization.hours_invalid), intervals do not overlap
// (organization.hours_overlap) and a day has at most 3 intervals
// (organization.hours_too_many).
func (h BusinessHours) Validate() error {
	for _, ivs := range h {
		if len(ivs) > maxIntervalsPerDay {
			return apperr.Invalid("organization.hours_too_many", "Un día puede tener como máximo 3 horarios.")
		}
		for _, iv := range ivs {
			if iv.Open < 0 || iv.Open >= iv.Close || iv.Close > endOfDay {
				return errHoursInvalid("Cada horario debe abrir antes de cerrar, entre las 00:00 y las 24:00.")
			}
		}
		sorted := slices.SortedFunc(slices.Values(ivs), func(a, b Interval) int { return int(a.Open - b.Open) })
		for i := 1; i < len(sorted); i++ {
			if sorted[i].Open < sorted[i-1].Close {
				return apperr.Invalid("organization.hours_overlap", "Los horarios de un mismo día no pueden cruzarse.")
			}
		}
	}
	return nil
}

// IsOpenAt reports whether the business is open at instant t, read as wall
// clock time in loc; a nil loc means America/Lima, the default zone. Seconds
// are ignored: an interval that closes at 20:00 is open at 19:59:59 and
// closed at 20:00:00.
func (h BusinessHours) IsOpenAt(t time.Time, loc *time.Location) bool {
	if loc == nil {
		loc = defaultLocation()
	}
	local := t.In(loc)
	now := Clock(local.Hour()*60 + local.Minute())
	for _, iv := range h[local.Weekday()] {
		if iv.Open <= now && now < iv.Close {
			return true
		}
	}
	return false
}

// DefaultHours returns Monday to Saturday 09:00–20:00, Sunday closed. Each
// call returns a new value.
func DefaultHours() BusinessHours {
	h := BusinessHours{}
	for d := time.Monday; d <= time.Saturday; d++ {
		h[d] = []Interval{{Open: 9 * 60, Close: 20 * 60}}
	}
	return h
}

// defaultLocation is America/Lima. Without a zone database it falls back to
// UTC-5, Peru's offset, which has had no daylight saving time since 1994.
var defaultLocation = sync.OnceValue(func() *time.Location {
	if loc, err := time.LoadLocation(defaultTimezone); err == nil {
		return loc
	}
	return time.FixedZone(defaultTimezone, -5*60*60)
})

func errHoursInvalid(msg string) *apperr.Error {
	return apperr.Invalid("organization.hours_invalid", msg)
}
