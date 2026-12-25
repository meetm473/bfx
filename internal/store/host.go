package store

import (
	"errors"
	"fmt"
	"net"
)

// Host returns the configured host when set. An empty host means auto-detect.
func Host(configured string) (string, error) {
	if configured != "" {
		return configured, nil
	}
	return PickHost()
}

// PickHost returns the first usable LAN IPv4 address.
func PickHost() (string, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "", fmt.Errorf("list network interfaces: %w", err)
	}
	for _, addr := range addrs {
		ipnet, ok := addr.(*net.IPNet)
		if !ok {
			continue
		}
		if isUsableIP(ipnet.IP) {
			return ipnet.IP.String(), nil
		}
	}
	return "", errors.New("no usable IPv4 address found")
}

func isUsableIP(ip net.IP) bool {
	ip = ip.To4()
	if ip == nil {
		return false
	}
	return !ip.IsLoopback() && !ip.IsLinkLocalUnicast() &&
		!ip.IsLinkLocalMulticast() && !ip.IsMulticast() && !ip.IsUnspecified()
}
