package ipintel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"tuiapp/internal/rdap"
)

type Registry interface {
	LookupIP(context.Context, netip.Addr) (rdap.IPNetwork, error)
}
type ASN struct {
	Number uint32 `json:"number"`
	Holder string `json:"holder"`
}
type Routing struct {
	Prefix  string   `json:"announced_prefix"`
	ASNs    []ASN    `json:"origin_asns"`
	Status  string   `json:"status"`
	Sources []string `json:"sources"`
}
type Reputation struct {
	Provider     string `json:"provider"`
	Status       string `json:"status"`
	Score        *int   `json:"abuse_confidence_score,omitempty"`
	Reports      *int   `json:"total_reports,omitempty"`
	LastReported string `json:"last_reported_at,omitempty"`
	WindowDays   int    `json:"window_days"`
	Source       string `json:"source,omitempty"`
}
type Report struct {
	SchemaVersion  int             `json:"schema_version"`
	IP             string          `json:"ip"`
	Classification Classification  `json:"classification"`
	Network        *rdap.IPNetwork `json:"registered_network,omitempty"`
	Routing        Routing         `json:"routing"`
	Reputation     Reputation      `json:"reputation"`
	Warnings       []string        `json:"warnings"`
	Retrieved      time.Time       `json:"retrieved_at"`
}
type Client struct {
	registry                     Registry
	http                         *http.Client
	ripeBase, abuseURL, abuseKey string
}

func NewClient(registry Registry, abuseKey string) *Client {
	return &Client{registry: registry, ripeBase: "https://stat.ripe.net/data", abuseURL: "https://api.abuseipdb.com/api/v2/check", abuseKey: abuseKey, http: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || req.URL.Scheme != "https" || req.URL.User != nil {
			return errors.New("unsafe or excessive service redirects")
		}
		if len(via) > 0 && via[0].Header.Get("Key") != "" && req.URL.Host != via[0].URL.Host {
			return errors.New("reputation service redirected to another host")
		}
		return nil
	}}}
}
func (c *Client) get(ctx context.Context, endpoint, key string, dest any) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return errors.New("service URL must use HTTPS")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Nexus-IP-Intelligence/1.0")
	if key != "" {
		req.Header.Set("Key", key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("service returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil {
		return err
	}
	if len(data) > 4<<20 {
		return errors.New("service response exceeds 4 MiB")
	}
	if json.Unmarshal(data, dest) != nil {
		return errors.New("service returned invalid JSON")
	}
	return nil
}
func (c *Client) routing(ctx context.Context, a netip.Addr) (Routing, error) {
	endpoint := c.ripeBase + "/network-info/data.json?resource=" + url.QueryEscape(a.String())
	out := Routing{Status: "Unavailable", Sources: []string{endpoint}}
	var raw struct {
		Status string `json:"status"`
		Data   struct {
			Prefix string        `json:"prefix"`
			ASNs   []json.Number `json:"asns"`
		} `json:"data"`
	}
	if err := c.get(ctx, endpoint, "", &raw); err != nil {
		return out, err
	}
	if raw.Status != "ok" {
		return out, errors.New("RIPEstat reported an unsuccessful query")
	}
	if raw.Data.Prefix == "" && len(raw.Data.ASNs) == 0 {
		out.Status = "No route observed by RIPE RIS"
		return out, nil
	}
	prefix, err := netip.ParsePrefix(raw.Data.Prefix)
	if err != nil || !prefix.Contains(a) {
		return out, errors.New("RIPEstat returned a prefix that does not contain this IP")
	}
	if len(raw.Data.ASNs) > 32 {
		return out, errors.New("RIPEstat returned too many origin ASNs")
	}
	out.Prefix = prefix.String()
	out.Status = "Observed by RIPE RIS"
	seen := map[uint32]bool{}
	for _, number := range raw.Data.ASNs {
		n, err := strconv.ParseUint(string(number), 10, 32)
		if err != nil || n == 0 {
			return Routing{Status: "Unavailable"}, errors.New("RIPEstat returned an invalid ASN")
		}
		if !seen[uint32(n)] {
			out.ASNs = append(out.ASNs, ASN{Number: uint32(n)})
			seen[uint32(n)] = true
		}
	}
	var failures []string
	for i := range out.ASNs {
		if i >= 8 {
			failures = append(failures, "Holder lookups limited to the first 8 origin ASNs")
			break
		}
		resource := fmt.Sprintf("AS%d", out.ASNs[i].Number)
		endpoint = c.ripeBase + "/as-overview/data.json?resource=" + resource
		var overview struct {
			Status string `json:"status"`
			Data   struct {
				Resource string `json:"resource"`
				Holder   string `json:"holder"`
			} `json:"data"`
		}
		if err := c.get(ctx, endpoint, "", &overview); err != nil {
			failures = append(failures, resource+" holder unavailable")
			continue
		}
		if overview.Status != "ok" || !strings.EqualFold(overview.Data.Resource, resource) {
			failures = append(failures, resource+" holder response mismatch")
			continue
		}
		out.ASNs[i].Holder = rdap.SafeText(overview.Data.Holder)
		out.Sources = append(out.Sources, endpoint)
	}
	if len(failures) > 0 {
		return out, errors.New(strings.Join(failures, "; "))
	}
	return out, nil
}
func (c *Client) reputation(ctx context.Context, a netip.Addr) (Reputation, error) {
	out := Reputation{Provider: "AbuseIPDB", Status: "Not configured — set NEXUS_ABUSEIPDB_KEY", WindowDays: 90}
	if c.abuseKey == "" {
		return out, nil
	}
	out.Status = "Unavailable"
	out.Source = c.abuseURL + "?ipAddress=" + url.QueryEscape(a.String()) + "&maxAgeInDays=90"
	var raw struct {
		Data struct {
			IP      string `json:"ipAddress"`
			Score   *int   `json:"abuseConfidenceScore"`
			Reports *int   `json:"totalReports"`
			Last    string `json:"lastReportedAt"`
		} `json:"data"`
	}
	if err := c.get(ctx, out.Source, c.abuseKey, &raw); err != nil {
		return out, err
	}
	returned, err := Parse(raw.Data.IP)
	if err != nil || returned != a || raw.Data.Score == nil || *raw.Data.Score < 0 || *raw.Data.Score > 100 || raw.Data.Reports == nil || *raw.Data.Reports < 0 {
		return out, errors.New("reputation service returned an incomplete or mismatched result")
	}
	out.Score, out.Reports, out.LastReported = raw.Data.Score, raw.Data.Reports, rdap.SafeText(raw.Data.Last)
	out.Status = "Checked — provider indicators, not a safety verdict"
	return out, nil
}
func (c *Client) Lookup(parent context.Context, input string) (Report, error) {
	a, err := Parse(input)
	if err != nil {
		return Report{}, err
	}
	r := Report{SchemaVersion: 1, IP: a.String(), Classification: Classify(a), Retrieved: time.Now().UTC(), Routing: Routing{Status: "Not queried"}, Reputation: Reputation{Provider: "AbuseIPDB", Status: "Not queried", WindowDays: 90}}
	if !r.Classification.Public {
		r.Warnings = []string{"Non-public/special-purpose address: external lookups skipped. Classification does not establish reachability."}
		return r, nil
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	var network rdap.IPNetwork
	var networkErr, routingErr, reputationErr error
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); network, networkErr = c.registry.LookupIP(ctx, a) }()
	go func() { defer wg.Done(); r.Routing, routingErr = c.routing(ctx, a) }()
	go func() { defer wg.Done(); r.Reputation, reputationErr = c.reputation(ctx, a) }()
	wg.Wait()
	if parent.Err() != nil {
		return Report{}, parent.Err()
	}
	if networkErr == nil {
		r.Network = &network
	}
	for _, item := range []struct {
		name string
		err  error
	}{{"RDAP", networkErr}, {"Routing", routingErr}, {"Reputation", reputationErr}} {
		if item.err != nil {
			message := item.err.Error()
			if c.abuseKey != "" {
				message = strings.ReplaceAll(message, c.abuseKey, "[redacted]")
			}
			r.Warnings = append(r.Warnings, item.name+": "+rdap.SafeText(message))
		}
	}
	return r, nil
}
