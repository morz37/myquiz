// Package netsvc reports how the host can be reached on the local network.
//
// macOS and iOS already resolve the machine's own <hostname>.local through the
// system Bonjour responder, so no custom mDNS responder is required for mode A
// (shared Wi-Fi): players can use either the LAN IP or the .local name.
package netsvc

import (
	"net"
	"os"
	"strings"
)

// PrimaryIPv4 returns the first private LAN IPv4 address, falling back to any
// non-loopback IPv4, or "" when none is available.
func PrimaryIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	var fallback string
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() {
			continue
		}
		ip := ipnet.IP.To4()
		if ip == nil {
			continue
		}
		if ip.IsPrivate() {
			return ip.String()
		}
		if fallback == "" {
			fallback = ip.String()
		}
	}
	return fallback
}

// AllIPv4 returns every non-loopback IPv4 address on the machine.
func AllIPv4() []string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	out := []string{}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() {
			continue
		}
		if ip := ipnet.IP.To4(); ip != nil {
			out = append(out, ip.String())
		}
	}
	return out
}

// SharingActive reports whether macOS Internet Sharing (mode C) looks enabled:
// it creates a bridge interface (bridge100…) with an IPv4 address.
func SharingActive() bool {
	ifaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, iface := range ifaces {
		if !strings.HasPrefix(iface.Name, "bridge") {
			continue
		}
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil && !ipnet.IP.IsLoopback() {
				return true
			}
		}
	}
	return false
}

// Hostname returns the local host name without a domain suffix.
func Hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(h, ".local")
}

// MDNSName returns the Bonjour name (<hostname>.local) Apple devices resolve.
func MDNSName() string {
	h := Hostname()
	if h == "" {
		return ""
	}
	return h + ".local"
}
