package domain

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/messages"
)

// metaNotification is the part of a WhatsApp Business Account webhook this
// module reads (Cloud API, field "messages").
type metaNotification struct {
	Object string `json:"object"`
	Entry  []struct {
		Changes []struct {
			Field string `json:"field"`
			Value struct {
				Metadata struct {
					PhoneNumberID string `json:"phone_number_id"`
				} `json:"metadata"`
				Contacts []struct {
					Profile struct {
						Name string `json:"name"`
					} `json:"profile"`
					WAID   string `json:"wa_id"`
					UserID string `json:"user_id"`
				} `json:"contacts"`
				Messages []metaMessage `json:"messages"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

type metaMessage struct {
	From       string `json:"from"`
	FromUserID string `json:"from_user_id"`
	ID         string `json:"id"`
	Timestamp  string `json:"timestamp"`
	Type       string `json:"type"`
	Text       struct {
		Body string `json:"body"`
	} `json:"text"`
	Image    captioned `json:"image"`
	Video    captioned `json:"video"`
	Document captioned `json:"document"`
}

type captioned struct {
	Caption string `json:"caption"`
}

// ParseMetaMessages returns the messages people wrote that a notification
// of Meta carries, in order. Other changes (statuses, echoes, account
// updates) carry none. received is used when a message has no valid time.
func ParseMetaMessages(body []byte, received time.Time) ([]messages.Received, error) {
	var n metaNotification
	if err := json.Unmarshal(body, &n); err != nil {
		return nil, fmt.Errorf("leer la notificación de Meta: %w", err)
	}
	var out []messages.Received
	for _, e := range n.Entry {
		for _, ch := range e.Changes {
			if ch.Field != "messages" {
				continue
			}
			v := ch.Value
			for _, m := range v.Messages {
				if m.ID == "" || (m.From == "" && m.FromUserID == "") {
					continue
				}
				c := messages.Contact{WhatsAppID: m.FromUserID, Phone: m.From}
				for _, vc := range v.Contacts {
					if (m.FromUserID != "" && vc.UserID == m.FromUserID) || (m.From != "" && vc.WAID == m.From) {
						c.ProfileName = vc.Profile.Name
						c.WhatsAppID = cmp.Or(c.WhatsAppID, vc.UserID)
						c.Phone = cmp.Or(c.Phone, vc.WAID)
						break
					}
				}
				c.WhatsAppID = cmp.Or(c.WhatsAppID, c.Phone)
				out = append(out, messages.Received{
					WAMID:         m.ID,
					PhoneNumberID: v.Metadata.PhoneNumberID,
					Contact:       c,
					Type:          cmp.Or(m.Type, "unsupported"),
					Text:          textOf(m),
					SentAt:        sentAt(m.Timestamp, received),
				})
			}
		}
	}
	return out, nil
}

func textOf(m metaMessage) string {
	switch m.Type {
	case "text":
		return m.Text.Body
	case "image":
		return m.Image.Caption
	case "video":
		return m.Video.Caption
	case "document":
		return m.Document.Caption
	}
	return ""
}

// sentAt reads Meta's timestamp, Unix seconds in a string.
func sentAt(ts string, received time.Time) time.Time {
	secs, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || secs <= 0 {
		return received.UTC()
	}
	return time.Unix(secs, 0).UTC()
}
