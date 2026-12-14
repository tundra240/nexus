package ipintel

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tuiapp/internal/rdap"
)

// Lines is shared by the styled viewer and text export. Provider values are
// normalized before display so exported text contains no terminal escapes.
func (r Report) Lines() []string {
	var lines []string
	section := func(s string) { lines = append(lines, "", "# "+s) }
	field := func(label, value string) {
		if value == "" {
			value = "Not published"
		}
		lines = append(lines, label+": "+rdap.SafeText(value))
	}
	field("IP", r.IP)
	field("Version", fmt.Sprintf("IPv%d", r.Classification.Version))
	field("Classification", r.Classification.Label)
	section("REGISTERED NETWORK")
	if r.Network == nil {
		field("Registration", "Unavailable / not queried")
	} else {
		n := r.Network
		field("Network name", n.Name)
		field("Registered operator", n.Operator)
		field("Handle", n.Handle)
		field("Registered range", n.Start+" – "+n.End)
		field("RIR", n.RIR)
		field("Registered country", n.Country)
		lines = append(lines, "Country describes registration data, not the device's location.")
	}
	section("ASN & ROUTING")
	field("Routing status", r.Routing.Status)
	field("Announced prefix", r.Routing.Prefix)
	if len(r.Routing.ASNs) == 0 {
		field("Origin ASN", "Unavailable / not observed")
	}
	for _, as := range r.Routing.ASNs {
		field(fmt.Sprintf("AS%d holder", as.Number), as.Holder)
	}
	section("REPUTATION")
	field("Provider", r.Reputation.Provider)
	field("Status", r.Reputation.Status)
	if r.Reputation.Score != nil {
		field("Abuse confidence", fmt.Sprintf("%d / 100", *r.Reputation.Score))
	}
	if r.Reputation.Reports != nil {
		field("Reports", fmt.Sprintf("%d (last %d days)", *r.Reputation.Reports, r.Reputation.WindowDays))
		field("Last reported", r.Reputation.LastReported)
	}
	lines = append(lines, "No reports or unavailable data do not establish that an IP is safe.")
	if len(r.Warnings) > 0 {
		section("LOOKUP NOTES")
		for _, w := range r.Warnings {
			lines = append(lines, rdap.SafeText(w))
		}
	}
	section("SOURCES")
	field("Retrieved (UTC)", r.Retrieved.Format("2006-01-02 15:04:05"))
	if r.Network != nil {
		field("RDAP", r.Network.Source)
	}
	for _, source := range r.Routing.Sources {
		field("RIPEstat", source)
	}
	if r.Reputation.Source != "" {
		field("Reputation", r.Reputation.Source)
	}
	field("Classification", "IANA special-purpose registry snapshot: 2026-12-05")
	return lines
}

// Export creates a unique report; existing reports are never overwritten.
func Export(r Report, dir, format string) (path string, err error) {
	if format != "json" && format != "txt" {
		return "", errors.New("report format must be json or txt")
	}
	a, err := Parse(r.IP)
	if err != nil {
		return "", err
	}
	var data []byte
	if format == "json" {
		data, err = json.MarshalIndent(r, "", "  ")
		if err != nil {
			return "", err
		}
	} else {
		data = []byte("NEXUS / OSINT-02 / IP Intelligence\n" + strings.Join(r.Lines(), "\n"))
	}
	data = append(data, '\n')
	dir, err = filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	name := "ip-" + strings.ReplaceAll(a.String(), ":", "_") + "-" + r.Retrieved.Format("20060102T150405Z") + "-*." + format
	f, err := os.CreateTemp(dir, name)
	if err != nil {
		return "", err
	}
	path = f.Name()
	defer func() {
		if err != nil {
			os.Remove(path)
		}
	}()
	if _, err = f.Write(data); err != nil {
		f.Close()
		return path, err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return path, err
	}
	err = f.Close()
	return path, err
}
