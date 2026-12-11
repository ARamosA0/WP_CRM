// Command fakemeta runs the fake Graph API as a process, for the
// end-to-end tests (scripts/e2e.sh). Besides the Graph API routes it
// serves control routes the tests call:
//
//	POST /_fake/signups    {code, waba_id, phone_number_id, display_phone_number, verified_name}
//	                       makes code the result of an Embedded Signup → 204
//	POST /_fake/messages   {phone_number_id, wamid, bsuid, phone, name, type, text, times}
//	                       sends the message webhook, signed, to the receptor
//	                       `times` times (1 by default) → 204
//	POST /_fake/account_updates {waba_id, event, reason}
//	                       sends the account_update webhook, signed → 204
//	POST /_fake/echoes     {phone_number_id, wamid, text}
//	                       sends the smb_message_echoes webhook, signed → 204
//
// Configuration: FAKEMETA_ADDR (127.0.0.1:8090), META_APP_ID,
// META_APP_SECRET and RECEPTOR_WEBHOOK_URL
// (http://127.0.0.1:8081/webhooks/meta).
package main

import (
	"cmp"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/tests/fakemeta"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	addr := cmp.Or(os.Getenv("FAKEMETA_ADDR"), "127.0.0.1:8090")
	webhookURL := cmp.Or(os.Getenv("RECEPTOR_WEBHOOK_URL"), "http://127.0.0.1:8081/webhooks/meta")
	fake := fakemeta.New(os.Getenv("META_APP_ID"), os.Getenv("META_APP_SECRET"))
	client := &http.Client{Timeout: 10 * time.Second}

	mux := http.NewServeMux()
	mux.Handle("/", fake.Handler())
	mux.HandleFunc("POST /_fake/signups", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Code               string `json:"code"`
			WABAID             string `json:"waba_id"`
			PhoneNumberID      string `json:"phone_number_id"`
			DisplayPhoneNumber string `json:"display_phone_number"`
			VerifiedName       string `json:"verified_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fake.AddSignup(in.Code, fakemeta.Number{
			WABAID: in.WABAID, PhoneNumberID: in.PhoneNumberID,
			DisplayPhoneNumber: in.DisplayPhoneNumber, VerifiedName: in.VerifiedName,
		})
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /_fake/messages", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			fakemeta.Message
			Times int `json:"times"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		body, err := fakemeta.MessageWebhook(in.Message)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		for range max(in.Times, 1) {
			if err := fake.Deliver(client, webhookURL, body); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /_fake/account_updates", deliver(fake, client, webhookURL, fakemeta.AccountUpdateWebhook))
	mux.HandleFunc("POST /_fake/echoes", deliver(fake, client, webhookURL, fakemeta.EchoWebhook))

	logger.Info("fakemeta escuchando", "addr", addr, "receptor", webhookURL)
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		logger.Error("fakemeta terminó", "error", err)
		os.Exit(1)
	}
}

// deliver is a control route that reads a T, builds its webhook with build
// and sends it, signed, to the receptor.
func deliver[T any](fake *fakemeta.Fake, client *http.Client, webhookURL string, build func(T) ([]byte, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in T
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		body, err := build(in)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := fake.Deliver(client, webhookURL, body); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
