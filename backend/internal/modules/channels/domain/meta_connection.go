package domain

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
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

// PhoneEcho is a message the business sent from the WhatsApp Business app
// of its phone (webhook field "smb_message_echoes").
type PhoneEcho struct {
	PhoneNumberID string
	// At is when it was sent, never later than when it reached NIMBRA.
	At time.Time
}

// The parts of a webhook about the connection. Each entry, change and echo
// is read on its own: one with an unexpected shape is left out without
// losing the others.
type (
	metaConnectionNotification struct {
		Entry []json.RawMessage `json:"entry"`
	}
	metaConnectionEntry struct {
		ID      string            `json:"id"`
		Time    unixTime          `json:"time"`
		Changes []json.RawMessage `json:"changes"`
	}
	metaConnectionChange struct {
		Field string          `json:"field"`
		Value json.RawMessage `json:"value"`
	}
	metaAccountUpdate struct {
		Event    string `json:"event"`
		WABAInfo struct {
			WABAID string `json:"waba_id"`
		} `json:"waba_info"`
		DisconnectionInfo struct {
			Reason string `json:"reason"`
		} `json:"disconnection_info"`
	}
	metaEchoes struct {
		Metadata struct {
			PhoneNumberID string `json:"phone_number_id"`
		} `json:"metadata"`
		MessageEchoes json.RawMessage `json:"message_echoes"`
	}
	metaEcho struct {
		Timestamp unixTime `json:"timestamp"`
	}
)

// ParseMetaConnection returns, in order, what a notification of Meta says
// about the connection: the account updates that disconnect or reconnect
// numbers (PARTNER_REMOVED, ACCOUNT_OFFBOARDED, ACCOUNT_RECONNECTED) and the
// messages the business sent from its phone. Other updates, and parts with
// an unexpected shape, are left out. A time that is missing, invalid or
// later than received counts as received: a time in the future would hide
// every report after it.
func ParseMetaConnection(body []byte, received time.Time) ([]StateReport, []PhoneEcho, error) {
	var n metaConnectionNotification
	if err := json.Unmarshal(body, &n); err != nil {
		return nil, nil, fmt.Errorf("leer la notificación de Meta: %w", err)
	}
	var reports []StateReport
	var echoes []PhoneEcho
	for _, rawEntry := range n.Entry {
		var e metaConnectionEntry
		if json.Unmarshal(rawEntry, &e) != nil {
			continue
		}
		for _, rawChange := range e.Changes {
			var ch metaConnectionChange
			if json.Unmarshal(rawChange, &ch) != nil {
				continue
			}
			switch ch.Field {
			case "account_update":
				if r, ok := accountReport(ch.Value, e, received); ok {
					reports = append(reports, r)
				}
			case "smb_message_echoes":
				echoes = append(echoes, phoneEchoes(ch.Value, received)...)
			}
		}
	}
	return reports, echoes, nil
}

func accountReport(value json.RawMessage, e metaConnectionEntry, received time.Time) (StateReport, bool) {
	var v metaAccountUpdate
	if json.Unmarshal(value, &v) != nil {
		return StateReport{}, false
	}
	r := StateReport{WABAID: clean(cmp.Or(v.WABAInfo.WABAID, e.ID)), At: e.Time.at(received)}
	switch v.Event {
	case "PARTNER_REMOVED", "ACCOUNT_OFFBOARDED":
		r.Reason = clean(cmp.Or(v.DisconnectionInfo.Reason, v.Event))
	case "ACCOUNT_RECONNECTED":
		r.Connected = true
	default:
		return StateReport{}, false
	}
	return r, r.WABAID != ""
}

func phoneEchoes(value json.RawMessage, received time.Time) []PhoneEcho {
	var v metaEchoes
	if json.Unmarshal(value, &v) != nil {
		return nil
	}
	phoneNumberID := clean(v.Metadata.PhoneNumberID)
	var raw []json.RawMessage
	if phoneNumberID == "" || json.Unmarshal(v.MessageEchoes, &raw) != nil {
		return nil
	}
	var out []PhoneEcho
	for _, r := range raw {
		var m metaEcho
		if json.Unmarshal(r, &m) != nil {
			continue
		}
		out = append(out, PhoneEcho{PhoneNumberID: phoneNumberID, At: m.Timestamp.at(received)})
	}
	return out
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
