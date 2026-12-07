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
