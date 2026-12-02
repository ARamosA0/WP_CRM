package domain_test

import (
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

func lima(t *testing.T) *time.Location { return location(t, "America/Lima") }

func location(t *testing.T, name string) *time.Location {
	t.Helper()
	l, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// instant parses an RFC 3339 instant written in the test itself.
func instant(t *testing.T, s string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("instante %q mal escrito en la prueba: %v", s, err)
	}
	return at
}

// assertInvalid checks that err is an *apperr.Error of KindInvalid with code.
func assertInvalid(t *testing.T, err error, code string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae == nil {
		t.Fatalf("err = %v, se esperaba un *apperr.Error con código %q", err, code)
	}
	if ae.Code != code || ae.Kind != apperr.KindInvalid {
		t.Fatalf("err = %q (kind %v), se esperaba %q (kind invalid)", ae.Code, ae.Kind, code)
	}
}

// assertValidation checks Validate's result: nil when code is "", otherwise
// a KindInvalid error with that code.
func assertValidation(t *testing.T, h domain.BusinessHours, code string) {
	t.Helper()
	err := h.Validate()
	if code == "" {
		if err != nil {
			t.Fatalf("Validate() = %v, se esperaba nil", err)
		}
		return
	}
	assertInvalid(t, err, code)
}

var nineToEight = []domain.Interval{{Open: 540, Close: 1200}}

// ---------------------------------------------------------------- IsOpenAt

func TestIsOpenAt_DefaultHoursInLima(t *testing.T) {
	h, loc := domain.DefaultHours(), lima(t)
	cases := []struct {
		at   string
		open bool
	}{
		{"2026-11-30T08:59:00-05:00", false}, // lunes
		{"2026-11-30T08:59:59-05:00", false}, // no redondea al minuto siguiente
		{"2026-11-30T09:00:00-05:00", true},
		{"2026-11-30T19:59:59-05:00", true},
		{"2026-11-30T20:00:00-05:00", false},
		{"2026-12-05T19:00:00-05:00", true},  // sábado también abre (no solo lunes a viernes)
		{"2026-12-06T12:00:00-05:00", false}, // domingo
		{"2026-12-01T14:00:00Z", true},       // 09:00 en Lima, martes
	}
	for _, c := range cases {
		if got := h.IsOpenAt(instant(t, c.at), loc); got != c.open {
			t.Errorf("%s: open=%v want %v", c.at, got, c.open)
		}
	}
}

// Catches evaluating the hour of a UTC instant in UTC (or in the instant's own
// location) instead of in Lima.
func TestIsOpenAt_UTCInstantIsReadInLimaTime(t *testing.T) {
	h, loc := domain.DefaultHours(), lima(t)
	cases := []struct {
		at   string
		open bool
	}{
		{"2026-12-01T13:59:00Z", false}, // martes 08:59 en Lima (en UTC serían las 13:59: abierto)
		{"2026-12-02T00:30:00Z", true},  // martes 19:30 en Lima (en UTC ya es miércoles 00:30: cerrado)
		{"2026-12-02T01:00:00Z", false}, // martes 20:00 en Lima
		{"2026-12-06T00:30:00Z", true},  // sábado 19:30 en Lima (en UTC ya es domingo: cerrado)
	}
	for _, c := range cases {
		if got := h.IsOpenAt(instant(t, c.at), loc); got != c.open {
			t.Errorf("%s: open=%v want %v", c.at, got, c.open)
		}
	}
}

// Catches taking the weekday from UTC: lunes 02:00 UTC es domingo 21:00 en Lima.
func TestIsOpenAt_UsesTheWeekdayInLima(t *testing.T) {
	mondayAllDay := domain.BusinessHours{time.Monday: {{Open: 0, Close: 1440}}}
	sundayNight := domain.BusinessHours{time.Sunday: {{Open: 20 * 60, Close: 22 * 60}}}
	cases := []struct {
		name string
		h    domain.BusinessHours
		at   string
		open bool
	}{
		{"domingo 21:00 en Lima no es lunes", mondayAllDay, "2026-11-30T02:00:00Z", false},
		{"lunes 00:00 en Lima", mondayAllDay, "2026-11-30T05:00:00Z", true},
		{"domingo 21:00 en Lima abre el domingo", sundayNight, "2026-11-30T02:00:00Z", true},
		{"domingo 22:00 en Lima ya cerró", sundayNight, "2026-11-30T03:00:00Z", false},
	}
	for _, c := range cases {
		if got := c.h.IsOpenAt(instant(t, c.at), lima(t)); got != c.open {
			t.Errorf("%s (%s): open=%v want %v", c.name, c.at, got, c.open)
		}
	}
}

func TestIsOpenAt_IntervalEndingAtMidnight(t *testing.T) {
	h := domain.BusinessHours{time.Friday: {{Open: 18 * 60, Close: 1440}}}
	at := instant(t, "2026-12-04T23:59:00-05:00")
	if !h.IsOpenAt(at, lima(t)) {
		t.Fatal("debería estar abierto a las 23:59")
	}
}

// Catches treating Close=1440 as minute 0 of the next day, and an Open of
// 00:00 as exclusive.
func TestIsOpenAt_MidnightBoundaries(t *testing.T) {
	fridayNight := domain.BusinessHours{time.Friday: {{Open: 18 * 60, Close: 1440}}}
	saturdayEarly := domain.BusinessHours{time.Saturday: {{Open: 0, Close: 60}}}
	cases := []struct {
		name string
		h    domain.BusinessHours
		at   string
		open bool
	}{
		{"viernes 17:59:59", fridayNight, "2026-12-04T17:59:59-05:00", false},
		{"viernes 18:00", fridayNight, "2026-12-04T18:00:00-05:00", true},
		{"viernes en el último instante", fridayNight, "2026-12-04T23:59:59.999999999-05:00", true},
		{"sábado 00:00 no hereda el cierre de las 24:00 del viernes", fridayNight, "2026-12-05T00:00:00-05:00", false},
		{"sábado 00:00 abre si el sábado empieza a las 00:00", saturdayEarly, "2026-12-05T00:00:00-05:00", true},
		{"sábado 01:00 ya cerró", saturdayEarly, "2026-12-05T01:00:00-05:00", false},
		{"viernes 23:30 no es sábado", saturdayEarly, "2026-12-04T23:30:00-05:00", false},
	}
	for _, c := range cases {
		if got := c.h.IsOpenAt(instant(t, c.at), lima(t)); got != c.open {
			t.Errorf("%s (%s): open=%v want %v", c.name, c.at, got, c.open)
		}
	}
}

// A day with a lunch break. Catches checking only the first interval, using
// the envelope from the first opening to the last closing, and assuming the
// intervals come sorted.
func TestIsOpenAt_DayWithSeveralIntervals(t *testing.T) {
	sorted := []domain.Interval{{Open: 540, Close: 780}, {Open: 900, Close: 1200}}
	unsorted := []domain.Interval{{Open: 900, Close: 1200}, {Open: 540, Close: 780}}
	cases := []struct {
		at   string
		open bool
	}{
		{"2026-11-30T08:59:00-05:00", false},
		{"2026-11-30T09:00:00-05:00", true},
		{"2026-11-30T12:59:00-05:00", true},
		{"2026-11-30T13:00:00-05:00", false},
		{"2026-11-30T14:59:00-05:00", false},
		{"2026-11-30T15:00:00-05:00", true},
		{"2026-11-30T19:59:00-05:00", true},
		{"2026-11-30T20:00:00-05:00", false},
	}
	for name, ivs := range map[string][]domain.Interval{"ordenados": sorted, "desordenados": unsorted} {
		h := domain.BusinessHours{time.Monday: ivs}
		for _, c := range cases {
			if got := h.IsOpenAt(instant(t, c.at), lima(t)); got != c.open {
				t.Errorf("%s %v, %s: open=%v want %v", name, ivs, c.at, got, c.open)
			}
		}
	}
}

// Catches ignoring loc (hard-coding Lima or using time.Local) and applying a
// fixed offset instead of the location's rules (Madrid is UTC+2 in July).
// America/Bogota would not catch it: it has Lima's offset.
func TestIsOpenAt_ReadsWallClockInTheGivenLocation(t *testing.T) {
	h := domain.DefaultHours()
	cases := []struct {
		loc  string
		at   string
		open bool
	}{
		{"Asia/Tokyo", "2026-12-01T03:00:00Z", true},     // martes 12:00 en Tokio (lunes 22:00 en Lima)
		{"Asia/Tokyo", "2026-12-01T23:30:00Z", false},    // miércoles 08:30 en Tokio (martes 18:30 en Lima)
		{"Asia/Tokyo", "2026-12-05T15:30:00Z", false},    // domingo 00:30 en Tokio (sábado 10:30 en Lima)
		{"Europe/Madrid", "2026-07-06T07:30:00Z", true},  // lunes 09:30 en Madrid (con UTC+1 serían las 08:30)
		{"Europe/Madrid", "2026-07-06T18:00:00Z", false}, // lunes 20:00 en Madrid (con UTC+1 serían las 19:00)
	}
	for _, c := range cases {
		if got := h.IsOpenAt(instant(t, c.at), location(t, c.loc)); got != c.open {
			t.Errorf("%s en %s: open=%v want %v", c.at, c.loc, got, c.open)
		}
	}
}

// ------------------------------------------------------------ DefaultHours

func TestDefaultHours_MondayToSaturdayNineToEightSundayClosed(t *testing.T) {
	h := domain.DefaultHours()
	for d := time.Monday; d <= time.Saturday; d++ {
		if !slices.Equal(h[d], nineToEight) {
			t.Errorf("%v = %v, se esperaba %v", d, h[d], nineToEight)
		}
	}
	if len(h[time.Sunday]) != 0 {
		t.Errorf("domingo = %v, se esperaba cerrado", h[time.Sunday])
	}
	for d := range h {
		if d < time.Sunday || d > time.Saturday {
			t.Errorf("día inexistente %d en el horario", d)
		}
	}
}

// Catches returning a package-level map (or its slices): editing one
// organization's hours would change the default of every later one.
func TestDefaultHours_EachCallReturnsANewValue(t *testing.T) {
	a := domain.DefaultHours()
	if len(a[time.Monday]) != 1 {
		t.Fatalf("DefaultHours() = %v", a)
	}
	a[time.Monday][0] = domain.Interval{Open: 600, Close: 700}
	a[time.Sunday] = []domain.Interval{{Open: 0, Close: 1440}}

	b := domain.DefaultHours()
	if !slices.Equal(b[time.Monday], nineToEight) {
		t.Errorf("lunes = %v tras editar otra copia, se esperaba %v", b[time.Monday], nineToEight)
	}
	if len(b[time.Sunday]) != 0 {
		t.Errorf("domingo = %v tras editar otra copia, se esperaba cerrado", b[time.Sunday])
	}
}

// Catches building every day from the same slice: editing Monday in place
// would also change Tuesday.
func TestDefaultHours_DaysDoNotShareIntervals(t *testing.T) {
	h := domain.DefaultHours()
	if len(h[time.Monday]) != 1 || len(h[time.Tuesday]) != 1 {
		t.Fatalf("DefaultHours() = %v", h)
	}
	h[time.Monday][0].Close = 780
	if !slices.Equal(h[time.Tuesday], nineToEight) {
		t.Errorf("martes = %v tras editar el lunes, se esperaba %v", h[time.Tuesday], nineToEight)
	}
}

func TestDefaultHours_PassesValidate(t *testing.T) {
	h := domain.DefaultHours()
	if len(h) == 0 {
		t.Fatal("DefaultHours() está vacío")
	}
	if err := h.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
}

// -------------------------------------------------------------- ParseClock

func TestParseClock_AcceptsHHMMUpTo2400(t *testing.T) {
	cases := []struct {
		in   string
		want domain.Clock
	}{
		{"00:00", 0},
		{"00:01", 1},
		{"09:30", 570},
		{"12:00", 720},
		{"20:00", 1200},
		{"23:59", 1439},
		{"24:00", 1440}, // cierre a la medianoche
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			got, err := domain.ParseClock(c.in)
			if err != nil || got != c.want {
				t.Fatalf("ParseClock(%q) = %d, %v; se esperaba %d", c.in, got, err, c.want)
			}
		})
	}
}

// Only "HH:MM" with two ASCII digits each is accepted. Catches parsing with
// strconv.Atoi (accepts signs), fmt.Sscanf (skips spaces, ignores the rest)
// and time.Parse("15:04") (accepts "9:30", rejects "24:00").
func TestParseClock_RejectsAnythingElse(t *testing.T) {
	for _, in := range []string{
		"", "abc", "9:30", "09:3", "0930", "09-30", "09:30:00", " 09:30", "09:30 ",
		"24:01", "25:00", "12:60", "99:99",
		"-1:00", "-0:30", "+9:30", "09:+5", "09:-0",
	} {
		t.Run(strconv.Quote(in), func(t *testing.T) {
			got, err := domain.ParseClock(in)
			if err == nil {
				t.Fatalf("ParseClock(%q) = %d, se esperaba un error", in, got)
			}
			assertInvalid(t, err, "organization.hours_invalid")
		})
	}
}

// ---------------------------------------------------------------- Validate

func TestValidate_RejectsBadHours(t *testing.T) {
	cases := map[string]domain.BusinessHours{
		"organization.hours_invalid": {time.Monday: {{Open: 600, Close: 600}}},
		"organization.hours_overlap": {time.Monday: {{Open: 540, Close: 780}, {Open: 720, Close: 900}}},
		"organization.hours_too_many": {time.Monday: {
			{Open: 0, Close: 60}, {Open: 60, Close: 120}, {Open: 120, Close: 180}, {Open: 180, Close: 240},
		}},
	}
	for code, h := range cases {
		var ae *apperr.Error
		if err := h.Validate(); !errors.As(err, &ae) || ae.Code != code {
			t.Errorf("%s: err = %v", code, err)
		}
	}
}

// Each limit is tested from both sides, so the valid case also catches an
// implementation that rejects too much.
func TestValidate_IntervalBounds(t *testing.T) {
	cases := []struct {
		name string
		iv   domain.Interval
		code string
	}{
		{"todo el día", domain.Interval{Open: 0, Close: 1440}, ""},
		{"abre a las 00:00", domain.Interval{Open: 0, Close: 1}, ""},
		{"cierra a las 24:00", domain.Interval{Open: 1080, Close: 1440}, ""},
		{"cierra después de las 24:00", domain.Interval{Open: 1080, Close: 1441}, "organization.hours_invalid"},
		{"abre a las 24:00", domain.Interval{Open: 1440, Close: 1441}, "organization.hours_invalid"},
		{"abre antes de las 00:00", domain.Interval{Open: -1, Close: 600}, "organization.hours_invalid"},
		{"cierra antes de abrir", domain.Interval{Open: 600, Close: 540}, "organization.hours_invalid"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertValidation(t, domain.BusinessHours{time.Wednesday: {c.iv}}, c.code)
		})
	}
}

// Catches "<=" instead of "<" (adjacent intervals are fine), comparing only
// neighbours in the given order, and false overlaps when the intervals come
// unsorted.
func TestValidate_Overlap(t *testing.T) {
	const overlap = "organization.hours_overlap"
	cases := []struct {
		name string
		ivs  []domain.Interval
		code string
	}{
		{"contiguos", []domain.Interval{{Open: 540, Close: 780}, {Open: 780, Close: 900}}, ""},
		{"traslape de un minuto", []domain.Interval{{Open: 540, Close: 781}, {Open: 780, Close: 900}}, overlap},
		{"desordenados sin traslape", []domain.Interval{{Open: 900, Close: 1000}, {Open: 540, Close: 600}}, ""},
		{"desordenados con traslape", []domain.Interval{{Open: 720, Close: 900}, {Open: 540, Close: 780}}, overlap},
		{"uno dentro de otro", []domain.Interval{{Open: 540, Close: 1200}, {Open: 600, Close: 700}}, overlap},
		{"iguales", []domain.Interval{{Open: 540, Close: 600}, {Open: 540, Close: 600}}, overlap},
		{
			"traslape entre intervalos no vecinos en la lista",
			[]domain.Interval{{Open: 540, Close: 700}, {Open: 800, Close: 900}, {Open: 600, Close: 650}},
			overlap,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertValidation(t, domain.BusinessHours{time.Thursday: c.ivs}, c.code)
		})
	}
}

// Catches counting intervals for the whole week instead of per day.
func TestValidate_AtMostThreeIntervalsPerDay(t *testing.T) {
	three := []domain.Interval{{Open: 0, Close: 60}, {Open: 120, Close: 180}, {Open: 240, Close: 300}}
	four := append(slices.Clone(three), domain.Interval{Open: 360, Close: 420})
	everyDay := domain.BusinessHours{}
	for d := time.Sunday; d <= time.Saturday; d++ {
		everyDay[d] = slices.Clone(three)
	}
	cases := []struct {
		name string
		h    domain.BusinessHours
		code string
	}{
		{"tres en un día", domain.BusinessHours{time.Monday: three}, ""},
		{"tres en cada día de la semana", everyDay, ""},
		{"cuatro en un día", domain.BusinessHours{time.Monday: four}, "organization.hours_too_many"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertValidation(t, c.h, c.code)
		})
	}
}

// A missing or empty day is a closed day. Catches looping Monday..Saturday
// (Sunday is time.Weekday 0) and stopping at the first day.
func TestValidate_ClosedDaysAreValidAndEveryDayIsChecked(t *testing.T) {
	cases := []struct {
		name string
		h    domain.BusinessHours
		code string
	}{
		{"sin horario", nil, ""},
		{"mapa vacío", domain.BusinessHours{}, ""},
		{"domingo vacío", domain.BusinessHours{time.Sunday: {}}, ""},
		{"intervalo inválido el domingo", domain.BusinessHours{time.Sunday: {{Open: 600, Close: 600}}}, "organization.hours_invalid"},
		{
			"traslape el sábado con otros días bien",
			domain.BusinessHours{
				time.Monday:   nineToEight,
				time.Friday:   nineToEight,
				time.Saturday: {{Open: 540, Close: 780}, {Open: 700, Close: 900}},
			},
			"organization.hours_overlap",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertValidation(t, c.h, c.code)
		})
	}
}
