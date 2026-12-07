// Package fakemeta is a fake of the parts of Meta's Graph API that
// NIMBRA calls, for the integration and end-to-end tests: the code exchange
// of Embedded Signup, the phone number lookup and the app subscription of a
// WhatsApp Business Account. Real Meta is never called from the tests.
package fakemeta

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// Number is a WhatsApp number as Meta knows it.
type Number struct {
	WABAID             string
	PhoneNumberID      string
	DisplayPhoneNumber string
	VerifiedName       string
}

// Fake answers like the Graph API for the Meta app AppID/AppSecret.
type Fake struct {
	AppID, AppSecret string

	mu         sync.Mutex
	codes      map[string]Number // unused signup codes
	tokens     map[string]Number // access token → the number it reaches
	subscribed []string          // WABA ids the app subscribed to
}

// New returns a Fake for the Meta app appID/appSecret.
func New(appID, appSecret string) *Fake {
	return &Fake{
		AppID:     appID,
		AppSecret: appSecret,
		codes:     map[string]Number{},
		tokens:    map[string]Number{},
	}
}

// AddSignup makes code the result of an Embedded Signup that connected n:
// exchanging it gives a token that reaches n. A code works once, like
// Meta's.
func (f *Fake) AddSignup(code string, n Number) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.codes[code] = n
}

// Subscribed reports whether the app subscribed to the webhooks of wabaID.
func (f *Fake) Subscribed(wabaID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.subscribed, wabaID)
}

// IssuedTokens returns every access token the fake gave out.
func (f *Fake) IssuedTokens() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.tokens))
	for tok := range f.tokens {
		out = append(out, tok)
	}
	return out
}

// Handler serves the Graph API routes under any version prefix.
func (f *Fake) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{version}/oauth/access_token", f.exchangeCode)
	mux.HandleFunc("POST /{version}/{waba}/subscribed_apps", f.subscribeApp)
	mux.HandleFunc("GET /{version}/{waba}/phone_numbers", f.phoneNumbers)
	mux.HandleFunc("GET /{version}/{id}", f.phoneNumber)
	return mux
}

func (f *Fake) exchangeCode(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("client_id") != f.AppID || q.Get("client_secret") != f.AppSecret {
		oauthError(w, "Error validating client secret.")
		return
	}
	f.mu.Lock()
	n, ok := f.codes[q.Get("code")]
	delete(f.codes, q.Get("code"))
	var tok string
	if ok {
		tok = "EAAfake" + randomHex()
		f.tokens[tok] = n
	}
	f.mu.Unlock()
	if !ok {
		oauthError(w, "Invalid verification code format.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"access_token": tok, "token_type": "bearer"})
}

func (f *Fake) subscribeApp(w http.ResponseWriter, r *http.Request) {
	n, ok := f.reach(r)
	if !ok || n.WABAID != r.PathValue("waba") {
		oauthError(w, "Unsupported post request.")
		return
	}
	f.mu.Lock()
	if !slices.Contains(f.subscribed, n.WABAID) {
		f.subscribed = append(f.subscribed, n.WABAID)
	}
	f.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (f *Fake) phoneNumbers(w http.ResponseWriter, r *http.Request) {
	n, ok := f.reach(r)
	if !ok || n.WABAID != r.PathValue("waba") {
		oauthError(w, "Unsupported get request.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": []any{map[string]any{
		"id":                   n.PhoneNumberID,
		"display_phone_number": n.DisplayPhoneNumber,
		"verified_name":        n.VerifiedName,
	}}})
}

func (f *Fake) phoneNumber(w http.ResponseWriter, r *http.Request) {
	n, ok := f.reach(r)
	if !ok || n.PhoneNumberID != r.PathValue("id") {
		oauthError(w, "Unsupported get request.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":                   n.PhoneNumberID,
		"display_phone_number": n.DisplayPhoneNumber,
		"verified_name":        n.VerifiedName,
	})
}

// reach returns the number the bearer token of r reaches.
func (f *Fake) reach(r *http.Request) (Number, bool) {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return Number{}, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.tokens[tok]
	return n, ok
}

// oauthError answers like Graph API errors: 400 with an OAuthException.
func oauthError(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, map[string]any{
		"error": map[string]any{"message": msg, "type": "OAuthException", "code": 100},
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func randomHex() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
