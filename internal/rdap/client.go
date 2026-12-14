// Package rdap retrieves public domain registration data without UI dependencies.
package rdap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const bootstrapURL = "https://data.iana.org/rdap/dns.json"
const maxResponse = 4 << 20

type bootstrap struct {
	Services [][][]string `json:"services"`
}

type Client struct {
	http         *http.Client
	bootstrapURL string
	mu           sync.Mutex
	registry     bootstrap
	expires      time.Time
	ipRegistries map[string]ipCache
}

func NewClient() *Client {
	return &Client{bootstrapURL: bootstrapURL, http: &http.Client{
		Timeout: 12 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many RDAP redirects")
			}
			return secureURL(req.URL)
		},
	}}
}

// Normalize accepts a domain, not a URL, address or arbitrary query. IDNs must
// use their ASCII (xn--) form; no approximate Unicode conversion is performed.
func Normalize(input string) (string, error) {
	domain := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(input), "."))
	if len(domain) > 253 || len(domain) == 0 || net.ParseIP(domain) != nil {
		return "", errors.New("Enter a domain name such as example.com, not an IP address.")
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return "", errors.New("Include the domain extension, for example example.com.")
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", errors.New("Domain labels must contain 1–63 letters, digits or hyphens, without leading or trailing hyphens.")
		}
		for _, r := range label {
			if r > 127 {
				return "", errors.New("For international domains, enter the ASCII/Punycode form (xn--...).")
			}
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return "", errors.New("Enter only a domain name, without https://, a path, port or email address.")
			}
		}
	}
	return domain, nil
}

func secureURL(u *url.URL) error {
	if u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return errors.New("RDAP service must use HTTPS without embedded credentials")
	}
	return nil
}

type HTTPError struct {
	Status     int
	RetryAfter string
}

func (e *HTTPError) Error() string {
	switch e.Status {
	case 404:
		return "No public RDAP record was found for this exact domain. This does not prove it is available to register."
	case 429:
		if e.RetryAfter != "" {
			return "The RDAP service is rate limiting requests. Retry-After: " + e.RetryAfter
		}
		return "The RDAP service is rate limiting requests. Wait before retrying."
	case 401, 403:
		return "The RDAP service denied access to this record."
	default:
		return fmt.Sprintf("RDAP service returned HTTP %d. Try again later.", e.Status)
	}
}

func (c *Client) get(ctx context.Context, endpoint string, dest any) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	if err = secureURL(u); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")
	req.Header.Set("User-Agent", "Nexus-Domain-Intelligence/1.0")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", &HTTPError{resp.StatusCode, SafeText(resp.Header.Get("Retry-After"))}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxResponse {
		return "", errors.New("RDAP response exceeds the 4 MiB limit")
	}
	if err = json.Unmarshal(data, dest); err != nil {
		return "", errors.New("The service returned invalid RDAP JSON.")
	}
	return resp.Request.URL.String(), nil
}

func (c *Client) registryFor(ctx context.Context) (bootstrap, error) {
	c.mu.Lock()
	reg, expires := c.registry, c.expires
	c.mu.Unlock()
	if time.Now().Before(expires) {
		return reg, nil
	}
	if _, err := c.get(ctx, c.bootstrapURL, &reg); err != nil {
		return bootstrap{}, fmt.Errorf("Load IANA RDAP directory: %w", err)
	}
	if len(reg.Services) == 0 {
		return bootstrap{}, errors.New("IANA returned an empty RDAP directory")
	}
	c.mu.Lock()
	c.registry, c.expires = reg, time.Now().Add(24*time.Hour)
	c.mu.Unlock()
	return reg, nil
}

// Discover uses the longest label-boundary match, as specified by RFC 9224.
func discover(reg bootstrap, domain string) ([]string, error) {
	longest := -1
	var endpoints []string
	matched := false
	for _, entry := range reg.Services {
		if len(entry) != 2 {
			continue
		}
		for _, suffix := range entry[0] {
			suffix = strings.ToLower(suffix)
			if domain != suffix && !strings.HasSuffix(domain, "."+suffix) {
				continue
			}
			if len(suffix) < longest {
				continue
			}
			if len(suffix) > longest {
				endpoints = nil
				longest = len(suffix)
			}
			matched = true
			for _, base := range entry[1] {
				u, err := url.Parse(base)
				if err != nil || secureURL(u) != nil || u.RawQuery != "" || u.Fragment != "" {
					continue
				}
				endpoints = append(endpoints, strings.TrimRight(u.String(), "/")+"/domain/"+url.PathEscape(domain))
			}
		}
	}
	if len(endpoints) == 0 {
		if matched {
			return nil, errors.New("IANA lists no HTTPS RDAP service for this domain extension.")
		}
		return nil, errors.New("No RDAP service is listed by IANA for this domain extension.")
	}
	return endpoints, nil
}

func (c *Client) Lookup(ctx context.Context, input string) (Result, error) {
	domain, err := Normalize(input)
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	reg, err := c.registryFor(ctx)
	if err != nil {
		return Result{}, err
	}
	endpoints, err := discover(reg, domain)
	if err != nil {
		return Result{}, err
	}
	for _, endpoint := range endpoints {
		var raw domainResponse
		var source string
		source, err = c.get(ctx, endpoint, &raw)
		if err == nil {
			if raw.ObjectClassName != "domain" {
				return Result{}, errors.New("The RDAP service did not return a domain record.")
			}
			returned, e := Normalize(raw.LDHName)
			if e != nil || returned != domain {
				return Result{}, errors.New("The RDAP response does not match the requested domain.")
			}
			return summarize(raw, source, time.Now().UTC()), nil
		}
		var status *HTTPError
		if ctx.Err() != nil || (errors.As(err, &status) && status.Status < 500) {
			break
		}
	}
	return Result{}, err
}
