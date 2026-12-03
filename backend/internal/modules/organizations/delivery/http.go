// Package delivery exposes the organizations use cases over HTTP.
package delivery

import (
	"fmt"
	"net/http"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
)

// Register adds the organizations routes to srv, each behind requireSession,
// which must put the caller's authctx.Principal in the request context:
//
//	GET /api/organization         the caller's business, with its hours
//	PUT /api/organization/hours   replaces its hours (owner only) → 204
//
// Hours travel as {"monday":[{"open":"09:00","close":"20:00"}],…}. A
// response lists all seven days, a closed one as []; a request may leave
// days out, and they become closed.
func Register(srv *httpserver.Server, s *application.Service, requireSession func(http.Handler) http.Handler) {
	h := handlers{s: s}
	srv.Handle("GET /api/organization", requireSession(http.HandlerFunc(h.get)))
	srv.Handle("PUT /api/organization/hours", requireSession(http.HandlerFunc(h.putHours)))
}

type handlers struct {
	s *application.Service
}

type intervalJSON struct {
	Open  *string `json:"open"`
	Close *string `json:"close"`
}

type organizationJSON struct {
	ID           string                    `json:"id"`
	Name         string                    `json:"name"`
	BusinessType string                    `json:"business_type"`
	Timezone     string                    `json:"timezone"`
	Hours        map[string][]intervalJSON `json:"hours"`
}

// dayKeys are the JSON keys of the days, indexed by time.Weekday.
var dayKeys = [7]string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

func (h handlers) get(w http.ResponseWriter, r *http.Request) {
	p, ok := authctx.From(r.Context())
	if !ok {
		httpserver.WriteError(w, nil, errNoSession())
		return
	}
	o, err := h.s.Get(r.Context(), p.OrganizationID)
	if err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, organizationJSON{
		ID:           o.ID.String(),
		Name:         o.Name,
		BusinessType: string(o.BusinessType),
		Timezone:     o.Timezone,
		Hours:        encodeHours(o.Hours),
	})
}

func (h handlers) putHours(w http.ResponseWriter, r *http.Request) {
	p, ok := authctx.From(r.Context())
	if !ok {
		httpserver.WriteError(w, nil, errNoSession())
		return
	}
	var body map[string][]intervalJSON
	if err := httpserver.DecodeJSON(r, &body); err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	hours, err := decodeHours(body)
	if err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	if err := h.s.UpdateHours(r.Context(), p, hours); err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func encodeHours(hours domain.BusinessHours) map[string][]intervalJSON {
	out := make(map[string][]intervalJSON, len(dayKeys))
	for d, key := range dayKeys {
		ivs := []intervalJSON{} // a closed day is [], never null
		for _, iv := range hours[time.Weekday(d)] {
			open, closing := formatClock(iv.Open), formatClock(iv.Close)
			ivs = append(ivs, intervalJSON{Open: &open, Close: &closing})
		}
		out[key] = ivs
	}
	return out
}

func decodeHours(body map[string][]intervalJSON) (domain.BusinessHours, error) {
	hours := domain.BusinessHours{}
	for key, ivs := range body {
		d, ok := weekdayOf(key)
		if !ok {
			return nil, apperr.Invalid("organization.hours_invalid", fmt.Sprintf("El día %q no existe.", key))
		}
		for _, iv := range ivs {
			if iv.Open == nil || iv.Close == nil {
				return nil, apperr.Invalid("organization.hours_invalid", "Cada horario necesita apertura y cierre.")
			}
			open, err := domain.ParseClock(*iv.Open)
			if err != nil {
				return nil, err
			}
			closing, err := domain.ParseClock(*iv.Close)
			if err != nil {
				return nil, err
			}
			hours[d] = append(hours[d], domain.Interval{Open: open, Close: closing})
		}
	}
	return hours, nil
}

func weekdayOf(key string) (time.Weekday, bool) {
	for d, k := range dayKeys {
		if k == key {
			return time.Weekday(d), true
		}
	}
	return 0, false
}

func formatClock(c domain.Clock) string {
	return fmt.Sprintf("%02d:%02d", c/60, c%60)
}

func errNoSession() error {
	return apperr.Unauthorized("auth.unauthenticated", "Inicia sesión para continuar.")
}
