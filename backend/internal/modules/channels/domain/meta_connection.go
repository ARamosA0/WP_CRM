package domain

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/messages"
)

// StateReport is what Meta reported about the connection of the numbers of
// a WhatsApp Business Account (webhook field "account_update").
type StateReport struct {
	WABAID    string `json:"waba_id"`
	Connected bool   `json:"connected"`
	// Reason is why Meta disconnected the numbers, as Meta says it
	// (PRIMARY_INACTIVITY, ACCOUNT_OFFBOARDED…); empty when Connected.
	Reason string    `json:"reason,omitempty"`
	At     time.Time `json:"at"`
}

// metaConnection is the part of a webhook about the connection: the
// account updates and the echoes of the phone (field "smb_message_echoes").
type metaConnection struct {
	Entry []struct {
		ID      string   `json:"id"`
		Time    unixTime `json:"time"`
		Changes []struct {
			Field string `json:"field"`
			Value struct {
				Event    string `json:"event"`
				WABAInfo struct {
					WABAID string `json:"waba_id"`
				} `json:"waba_info"`
				DisconnectionInfo struct {
					Reason string `json:"reason"`
				} `json:"disconnection_info"`
				Metadata struct {
					PhoneNumberID string `json:"phone_number_id"`
				} `json:"metadata"`
				MessageEchoes []struct {
					ID        string   `json:"id"`
					Timestamp unixTime `json:"timestamp"`
				} `json:"message_echoes"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

// ParseMetaConnection returns, in order, what a notification of Meta says
// about the connection: the account updates that disconnect or reconnect
// numbers (PARTNER_REMOVED, ACCOUNT_OFFBOARDED, ACCOUNT_RECONNECTED) and the
// messages the business sent from its phone. Other updates are left out. A
// time that is missing, invalid or later than received counts as received:
// a time in the future would hide every report after it.
func ParseMetaConnection(body []byte, received time.Time) ([]StateReport, []messages.PhoneEcho, error) {
	var n metaConnection
	if err := json.Unmarshal(body, &n); err != nil {
		return nil, nil, fmt.Errorf("leer la notificación de Meta: %w", err)
	}
	var reports []StateReport
	var echoes []messages.PhoneEcho
	for _, e := range n.Entry {
		for _, ch := range e.Changes {
			v := ch.Value
			switch ch.Field {
			case "account_update":
				r := StateReport{WABAID: clean(cmp.Or(v.WABAInfo.WABAID, e.ID)), At: e.Time.at(received)}
				switch v.Event {
				case "PARTNER_REMOVED", "ACCOUNT_OFFBOARDED":
					r.Reason = clean(cmp.Or(v.DisconnectionInfo.Reason, v.Event))
				case "ACCOUNT_RECONNECTED":
					r.Connected = true
				default:
					continue
				}
				if r.WABAID != "" {
					reports = append(reports, r)
				}
			case "smb_message_echoes":
				for _, m := range v.MessageEchoes {
					if v.Metadata.PhoneNumberID == "" {
						continue
					}
					echoes = append(echoes, messages.PhoneEcho{
						WAMID:         clean(m.ID),
						PhoneNumberID: v.Metadata.PhoneNumberID,
						SentAt:        m.Timestamp.at(received),
					})
				}
			}
		}
	}
	return reports, echoes, nil
}

// unixTime is a time in Unix seconds, as a number or in a string: Meta's
// examples use both. Anything else reads as 0.
type unixTime int64

func (u *unixTime) UnmarshalJSON(b []byte) error {
	secs, err := strconv.ParseInt(strings.Trim(string(b), `"`), 10, 64)
	if err != nil {
		secs = 0
	}
	*u = unixTime(secs)
	return nil
}

func (u unixTime) at(received time.Time) time.Time {
	if u <= 0 || int64(u) > received.Unix() {
		return received.UTC()
	}
	return time.Unix(int64(u), 0).UTC()
}
