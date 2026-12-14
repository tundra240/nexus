package rdap

import (
	"encoding/json"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

type Event struct {
	Action string `json:"eventAction"`
	Date   string `json:"eventDate"`
}
type Notice struct {
	Title       string   `json:"title"`
	Description []string `json:"description"`
}
type Contact struct {
	Roles                     []string
	Name, Organization, Email string
}
type Result struct {
	Domain, UnicodeName, Handle, Registrar, RegistrarID, DNSSEC, Source string
	Status, Nameservers                                                 []string
	Events                                                              []Event
	Contacts                                                            []Contact
	Notices                                                             []Notice
	Retrieved                                                           time.Time
}
type entity struct {
	Handle    string          `json:"handle"`
	Roles     []string        `json:"roles"`
	VCard     json.RawMessage `json:"vcardArray"`
	PublicIDs []struct {
		Type       string `json:"type"`
		Identifier string `json:"identifier"`
	} `json:"publicIds"`
	Entities []entity `json:"entities"`
}
type domainResponse struct {
	ObjectClassName string   `json:"objectClassName"`
	LDHName         string   `json:"ldhName"`
	UnicodeName     string   `json:"unicodeName"`
	Handle          string   `json:"handle"`
	Status          []string `json:"status"`
	Events          []Event  `json:"events"`
	Nameservers     []struct {
		LDHName string `json:"ldhName"`
	} `json:"nameservers"`
	SecureDNS *struct {
		DelegationSigned *bool `json:"delegationSigned"`
	} `json:"secureDNS"`
	Entities []entity `json:"entities"`
	Notices  []Notice `json:"notices"`
	Remarks  []Notice `json:"remarks"`
}

// SafeText prevents registry-controlled strings from executing terminal control
// sequences or spoofing layout with embedded newlines and direction controls.
func SafeText(s string) string {
	s = ansi.Strip(s)
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return ' '
		}
		return r
	}, s)
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > 2048 {
		return string(r[:2048]) + "…"
	}
	return string(r)
}
func safeList(list []string) []string {
	var out []string
	for _, s := range list {
		if s = SafeText(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
func contact(e entity) Contact {
	c := Contact{Roles: safeList(e.Roles)}
	var card []json.RawMessage
	if json.Unmarshal(e.VCard, &card) != nil || len(card) != 2 {
		return c
	}
	var fields [][]json.RawMessage
	if json.Unmarshal(card[1], &fields) != nil {
		return c
	}
	for _, field := range fields {
		if len(field) < 4 {
			continue
		}
		var key, value string
		if json.Unmarshal(field[0], &key) != nil {
			continue
		}
		if json.Unmarshal(field[3], &value) != nil {
			var parts []string
			if json.Unmarshal(field[3], &parts) == nil {
				value = strings.Join(parts, " / ")
			}
		}
		switch key {
		case "fn":
			c.Name = SafeText(value)
		case "org":
			c.Organization = SafeText(value)
		case "email":
			c.Email = SafeText(value)
		}
	}
	return c
}
func summarize(raw domainResponse, source string, now time.Time) Result {
	r := Result{Domain: SafeText(raw.LDHName), UnicodeName: SafeText(raw.UnicodeName), Handle: SafeText(raw.Handle), Status: safeList(raw.Status), Source: SafeText(source), Retrieved: now, DNSSEC: "Not published"}
	if raw.SecureDNS != nil && raw.SecureDNS.DelegationSigned != nil {
		if *raw.SecureDNS.DelegationSigned {
			r.DNSSEC = "Signed delegation"
		} else {
			r.DNSSEC = "Unsigned delegation"
		}
	}
	for _, ns := range raw.Nameservers {
		if name := SafeText(ns.LDHName); name != "" {
			r.Nameservers = append(r.Nameservers, name)
		}
	}
	for _, event := range raw.Events {
		r.Events = append(r.Events, Event{SafeText(event.Action), SafeText(event.Date)})
	}
	for _, notice := range append(raw.Notices, raw.Remarks...) {
		r.Notices = append(r.Notices, Notice{SafeText(notice.Title), safeList(notice.Description)})
	}
	var walk func([]entity, int)
	walk = func(entities []entity, depth int) {
		if depth > 8 {
			return
		}
		for _, e := range entities {
			if len(r.Contacts) >= 100 {
				return
			}
			c := contact(e)
			for _, role := range c.Roles {
				if role == "registrar" && r.Registrar == "" {
					r.Registrar = c.Name
					if r.Registrar == "" {
						r.Registrar = c.Organization
					}
					if r.Registrar == "" {
						r.Registrar = SafeText(e.Handle)
					}
					for _, id := range e.PublicIDs {
						if strings.EqualFold(id.Type, "IANA Registrar ID") {
							r.RegistrarID = SafeText(id.Identifier)
						}
					}
				}
			}
			r.Contacts = append(r.Contacts, c)
			walk(e.Entities, depth+1)
		}
	}
	walk(raw.Entities, 0)
	return r
}
