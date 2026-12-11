package fakemeta

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// Message is a message a person writes to a business number.
type Message struct {
	PhoneNumberID string `json:"phone_number_id"`
	WAMID         string `json:"wamid"`
	// BSUID is the business-scoped user id of the person.
	BSUID string `json:"bsuid"`
	// Phone is empty when WhatsApp does not share it.
	Phone string `json:"phone"`
	Name  string `json:"name"`
	// Type is text, image, audio…; Text is the body of a text or the
	// caption of a photo.
	Type string    `json:"type"`
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// MessageWebhook returns the body Meta's Cloud API sends for m (field
// "messages").
func MessageWebhook(m Message) ([]byte, error) {
	at := m.At
	if at.IsZero() {
		at = time.Now()
	}
	contact := map[string]any{"profile": map[string]any{"name": m.Name}, "user_id": m.BSUID}
	msg := map[string]any{
		"from_user_id": m.BSUID,
		"id":           m.WAMID,
		"timestamp":    strconv.FormatInt(at.Unix(), 10),
		"type":         m.Type,
	}
	if m.Phone != "" {
		contact["wa_id"] = m.Phone
		msg["from"] = m.Phone
	}
	switch m.Type {
	case "text":
		msg["text"] = map[string]any{"body": m.Text}
	case "image", "video", "document":
		msg[m.Type] = map[string]any{"id": "media-" + m.WAMID, "mime_type": "application/octet-stream", "caption": m.Text}
	default:
		msg[m.Type] = map[string]any{"id": "media-" + m.WAMID}
	}
	return json.Marshal(map[string]any{
		"object": "whatsapp_business_account",
		"entry": []any{map[string]any{
			"id": "waba-de-" + m.PhoneNumberID,
			"changes": []any{map[string]any{
				"field": "messages",
				"value": map[string]any{
					"messaging_product": "whatsapp",
					"metadata":          map[string]any{"phone_number_id": m.PhoneNumberID},
					"contacts":          []any{contact},
					"messages":          []any{msg},
				},
			}},
		}},
	})
}

// AccountUpdate is what Meta reports about a WhatsApp Business Account:
// Event is PARTNER_REMOVED, ACCOUNT_OFFBOARDED, ACCOUNT_RECONNECTED…, and
// Reason the reason of a PARTNER_REMOVED (PRIMARY_INACTIVITY…).
type AccountUpdate struct {
	WABAID string    `json:"waba_id"`
	Event  string    `json:"event"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// AccountUpdateWebhook returns the body Meta sends for u (field
// "account_update"). PARTNER_REMOVED names the account in waba_info; the
// other events only in the entry.
func AccountUpdateWebhook(u AccountUpdate) ([]byte, error) {
	at := u.At
	if at.IsZero() {
		at = time.Now()
	}
	value := map[string]any{"event": u.Event}
	entryID := u.WABAID
	if u.Event == "PARTNER_REMOVED" {
		entryID = "negocio-en-meta"
		value["waba_info"] = map[string]any{"waba_id": u.WABAID, "owner_business_id": "negocio-en-meta"}
		if u.Reason != "" {
			value["disconnection_info"] = map[string]any{"reason": u.Reason, "initiated_by": "SYSTEM"}
		}
	}
	return json.Marshal(map[string]any{
		"object": "whatsapp_business_account",
		"entry": []any{map[string]any{
			"id":      entryID,
			"time":    at.Unix(),
			"changes": []any{map[string]any{"field": "account_update", "value": value}},
		}},
	})
}

// Echo is a message the business sends from the WhatsApp Business app of
// its phone.
type Echo struct {
	PhoneNumberID string    `json:"phone_number_id"`
	WAMID         string    `json:"wamid"`
	Text          string    `json:"text"`
	At            time.Time `json:"at"`
}

// EchoWebhook returns the body Meta sends for e (field
// "smb_message_echoes").
func EchoWebhook(e Echo) ([]byte, error) {
	at := e.At
	if at.IsZero() {
		at = time.Now()
	}
	return json.Marshal(map[string]any{
		"object": "whatsapp_business_account",
		"entry": []any{map[string]any{
			"id": "waba-de-" + e.PhoneNumberID,
			"changes": []any{map[string]any{
				"field": "smb_message_echoes",
				"value": map[string]any{
					"messaging_product": "whatsapp",
					"metadata":          map[string]any{"phone_number_id": e.PhoneNumberID},
					"message_echoes": []any{map[string]any{
						"from":      "negocio",
						"id":        e.WAMID,
						"timestamp": strconv.FormatInt(at.Unix(), 10),
						"type":      "text",
						"text":      map[string]any{"body": e.Text},
					}},
				},
			}},
		}},
	})
}

// Sign returns the X-Hub-Signature-256 Meta sends for body.
func (f *Fake) Sign(body []byte) string {
	mac := hmac.New(sha256.New, []byte(f.AppSecret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// Deliver posts body, signed, to the receptor's webhook URL, as Meta does.
func (f *Fake) Deliver(client *http.Client, webhookURL string, body []byte) error {
	req, err := http.NewRequest(http.MethodPost, webhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", f.Sign(body))
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("el receptor respondió %d", resp.StatusCode)
	}
	return nil
}
