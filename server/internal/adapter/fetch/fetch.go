// Package fetch downloads source pages so quotes can be checked. URLs come from outside, so every
// connection, redirects included, is restricted to public IP addresses.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"syscall"
	"time"
)

const maxBytes = 3 << 20

var blocked = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("224.0.0.0/3"),
}

var (
	globalV6  = netip.MustParsePrefix("2000::/3") // for IPv6 only global unicast is allowed
	sixToFour = netip.MustParsePrefix("2002::/16")
)

func IsPublicAddress(s string) bool {
	ip, err := netip.ParseAddr(s)
	if err != nil {
		return false
	}
	ip = ip.Unmap().WithZone("")
	if ip.Is4() {
		for _, p := range blocked {
			if p.Contains(ip) {
				return false
			}
		}
		return true
	}
	return globalV6.Contains(ip) && !sixToFour.Contains(ip)
}

type Fetcher struct{ client *http.Client }

func New() *Fetcher {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		// Checked on the address actually dialled, so DNS answers and redirects cannot reach inside.
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil || !IsPublicAddress(host) {
				return fmt.Errorf("%s is not a public address", host)
			}
			return nil
		},
	}
	return &Fetcher{client: &http.Client{
		Timeout: 15 * time.Second,
		// No proxy from the environment: the check must apply to the real destination.
		Transport: &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 10 * time.Second},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" && req.URL.Scheme != "http" {
				return errors.New("unsupported protocol")
			}
			return nil
		},
	}}
}

var textual = regexp.MustCompile(`text|json|xml`)

func (f *Fetcher) Fetch(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "newspaper-source-check/1.0")
	req.Header.Set("Accept", "text/html,text/plain,application/json;q=0.8")
	res, err := f.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", res.StatusCode)
	}
	if t := res.Header.Get("Content-Type"); !textual.MatchString(t) {
		return "", fmt.Errorf("unsupported content type %s", t)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBytes)) // a longer page is read up to the limit
	return string(body), err
}
