package system

import (
	"context"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

// Router name: the device's name in the router's DNS (F-55).
//
// Many routers enter the hostname a device sends with its DHCP request into
// their own DNS, under the local domain they hand out via DHCP
// (smartfinch-pi.fritz.box on a FRITZ!Box, smartfinch-pi.lan on OpenWrt).
// Unlike <name>.local this needs no mDNS, so it opens on every phone that
// asks the router for names, and unlike the IP address it survives a new
// DHCP lease. NetworkManager writes that domain into /etc/resolv.conf
// ("search" or "domain"). The name is reported only after a lookup through
// the router confirmed that it points at the device's primary address: not
// every router enters names, and some resolvers answer unknown names with an
// address of their own.

const (
	// routerNameTTL: a router enters a name when the lease is handed out, so
	// a few minutes are enough to notice a change.
	routerNameTTL           = 5 * time.Minute
	routerNameLookupTimeout = 2 * time.Second
	resolvConfPath          = "/etc/resolv.conf"
)

// routerNameLookup resolves a host name to its addresses (net.Resolver).
type routerNameLookup func(ctx context.Context, host string) ([]string, error)

// routerNameCache remembers the confirmed router name of one hostname and
// address. Status calls get, which never blocks: a stale or missing result
// starts one lookup in the background, and the next call reports it.
type routerNameCache struct {
	mu        sync.Mutex
	key       string // hostname, address and domains of the last check
	name      string // confirmed name of that check, "" if none
	checkedAt time.Time
	running   bool
	lookup    routerNameLookup
	now       func() time.Time
}

func newRouterNameCache() *routerNameCache {
	return &routerNameCache{lookup: net.DefaultResolver.LookupHost, now: time.Now}
}

// get returns the confirmed router name for hostname and addr, or "" while
// none is confirmed yet. It refreshes the result in the background once it
// is older than routerNameTTL or names another hostname, address or domain.
func (c *routerNameCache) get(hostname, addr string, domains []string) string {
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	if hostname == "" || addr == "" || len(domains) == 0 {
		return ""
	}
	key := hostname + "|" + addr + "|" + strings.Join(domains, ",")
	c.mu.Lock()
	defer c.mu.Unlock()
	current := c.key == key
	if (!current || c.now().Sub(c.checkedAt) >= routerNameTTL) && !c.running {
		c.running = true
		go c.refresh(key, hostname, addr, domains)
	}
	if !current {
		return ""
	}
	return c.name
}

// refresh looks up hostname in every domain and keeps the first name that
// resolves to addr.
func (c *routerNameCache) refresh(key, hostname, addr string, domains []string) {
	name := ""
	for _, domain := range domains {
		candidate := hostname + "." + domain
		ctx, cancel := context.WithTimeout(context.Background(), routerNameLookupTimeout)
		// The trailing dot keeps the resolver from appending search domains.
		addrs, err := c.lookup(ctx, candidate+".")
		cancel()
		if err == nil && containsAddress(addrs, addr) {
			name = candidate
			break
		}
	}
	c.mu.Lock()
	c.key, c.name, c.checkedAt, c.running = key, name, c.now(), false
	c.mu.Unlock()
}

func containsAddress(addrs []string, addr string) bool {
	for _, a := range addrs {
		if a == addr {
			return true
		}
	}
	return false
}

// RouterName returns the device's confirmed name in the router's DNS
// ("smartfinch-pi.fritz.box"), or "" without one. hostname and addr are the
// current hostname and primary IPv4 address. In the hotspot there is no
// router. Safe mode simulates <hostname>.lan.
func (a *Adapter) RouterName(hostname, addr string) string {
	if addr == "" || addr == HotspotAddress {
		return ""
	}
	if a.mode != "real" {
		if hostname == "" {
			return ""
		}
		return strings.ToLower(hostname) + ".lan"
	}
	data, err := os.ReadFile(resolvConfPath)
	if err != nil {
		return ""
	}
	return a.routerName.get(hostname, addr, localDomains(string(data)))
}

// localDomains reads the local domains from resolv.conf ("search" and
// "domain"), in order and without duplicates. "local" is mDNS, not the
// router. Every other domain, "localdomain" included (UniFi, pfSense), is
// checked: the lookup decides, not the name of the domain.
func localDomains(resolvConf string) []string {
	var domains []string
	seen := map[string]bool{}
	for _, line := range strings.Split(resolvConf, "\n") {
		if i := strings.IndexAny(line, "#;"); i >= 0 {
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || (fields[0] != "search" && fields[0] != "domain") {
			continue
		}
		for _, d := range fields[1:] {
			d = strings.TrimSuffix(strings.ToLower(d), ".")
			if d == "" || d == "local" || seen[d] {
				continue
			}
			seen[d] = true
			domains = append(domains, d)
		}
	}
	return domains
}
