package rdap

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

type IPNetwork struct {
	Name     string `json:"name"`
	Handle   string `json:"handle"`
	Operator string `json:"operator"`
	Start    string `json:"start_address"`
	End      string `json:"end_address"`
	Country  string `json:"registered_country"`
	RIR      string `json:"rir"`
	Source   string `json:"source"`
}
type ipCache struct {
	registry bootstrap
	expires  time.Time
}
type ipResponse struct {
	ObjectClass string   `json:"objectClassName"`
	Name        string   `json:"name"`
	Handle      string   `json:"handle"`
	Start       string   `json:"startAddress"`
	End         string   `json:"endAddress"`
	Country     string   `json:"country"`
	Entities    []entity `json:"entities"`
}

func (c *Client) ipRegistry(ctx context.Context, version string) (bootstrap, error) {
	c.mu.Lock()
	cached := c.ipRegistries[version]
	c.mu.Unlock()
	if time.Now().Before(cached.expires) {
		return cached.registry, nil
	}
	var reg bootstrap
	if _, err := c.get(ctx, "https://data.iana.org/rdap/"+version+".json", &reg); err != nil {
		return reg, fmt.Errorf("IANA IP directory: %w", err)
	}
	if len(reg.Services) == 0 {
		return reg, errors.New("IANA IP directory was empty")
	}
	c.mu.Lock()
	if c.ipRegistries == nil {
		c.ipRegistries = make(map[string]ipCache)
	}
	c.ipRegistries[version] = ipCache{reg, time.Now().Add(24 * time.Hour)}
	c.mu.Unlock()
	return reg, nil
}
func ipEndpoints(reg bootstrap, addr netip.Addr) ([]string, error) {
	bits := -1
	var endpoints []string
	for _, entry := range reg.Services {
		if len(entry) != 2 {
			continue
		}
		for _, block := range entry[0] {
			prefix, err := netip.ParsePrefix(block)
			if err != nil || !prefix.Contains(addr) || prefix.Bits() < bits {
				continue
			}
			if prefix.Bits() > bits {
				bits = prefix.Bits()
				endpoints = nil
			}
			for _, base := range entry[1] {
				u, err := url.Parse(base)
				if err == nil && secureURL(u) == nil && u.RawQuery == "" && u.Fragment == "" {
					endpoints = append(endpoints, strings.TrimRight(base, "/")+"/ip/"+addr.String())
				}
			}
		}
	}
	if len(endpoints) == 0 {
		return nil, errors.New("No HTTPS RDAP service is listed for this IP allocation")
	}
	return endpoints, nil
}
func rirName(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	host := u.Hostname()
	for _, rir := range []struct{ host, name string }{{"rdap.arin.net", "ARIN"}, {"rdap.db.ripe.net", "RIPE NCC"}, {"rdap.apnic.net", "APNIC"}, {"rdap.afrinic.net", "AFRINIC"}, {"rdap.lacnic.net", "LACNIC"}} {
		if host == rir.host {
			return rir.name
		}
	}
	return "Not identified"
}

func (c *Client) LookupIP(ctx context.Context, addr netip.Addr) (IPNetwork, error) {
	addr = addr.Unmap()
	version := "ipv6"
	if addr.Is4() {
		version = "ipv4"
	}
	reg, err := c.ipRegistry(ctx, version)
	if err != nil {
		return IPNetwork{}, err
	}
	endpoints, err := ipEndpoints(reg, addr)
	if err != nil {
		return IPNetwork{}, err
	}
	for _, endpoint := range endpoints {
		var raw ipResponse
		var source string
		source, err = c.get(ctx, endpoint, &raw)
		if err != nil {
			var status *HTTPError
			if errors.As(err, &status) && status.Status == 404 {
				return IPNetwork{}, errors.New("No public IP registration record found")
			}
			if ctx.Err() != nil || (errors.As(err, &status) && status.Status < 500) {
				break
			}
			continue
		}
		start, e1 := netip.ParseAddr(raw.Start)
		end, e2 := netip.ParseAddr(raw.End)
		if raw.ObjectClass != "ip network" || e1 != nil || e2 != nil || start.BitLen() != addr.BitLen() || end.BitLen() != addr.BitLen() || start.Compare(addr) > 0 || end.Compare(addr) < 0 {
			return IPNetwork{}, errors.New("RDAP returned a network range that does not contain the requested IP")
		}
		n := IPNetwork{Name: SafeText(raw.Name), Handle: SafeText(raw.Handle), Start: start.String(), End: end.String(), Country: SafeText(raw.Country), RIR: rirName(source), Source: SafeText(source)}
		var walk func([]entity, int)
		walk = func(entities []entity, depth int) {
			if depth > 8 || n.Operator != "" {
				return
			}
			for _, e := range entities {
				for _, role := range e.Roles {
					if role == "registrant" {
						co := contact(e)
						n.Operator = co.Organization
						if n.Operator == "" {
							n.Operator = co.Name
						}
						if n.Operator != "" {
							return
						}
					}
				}
				walk(e.Entities, depth+1)
			}
		}
		walk(raw.Entities, 0)
		return n, nil
	}
	return IPNetwork{}, err
}
