package store

import (
	"net"
	"testing"
)

func TestIsUsableIP(t *testing.T) {
	tests := []struct {
		ip   string
		want bool
	}{
		{ip: "127.0.0.1", want: false},   // loopback
		{ip: "::1", want: false},         // IPv6 loopback
		{ip: "169.254.1.2", want: false}, // link-local
		{ip: "fe80::1", want: false},     // IPv6 link-local
		{ip: "0.0.0.0", want: false},     // unspecified
		{ip: "224.0.0.1", want: false},   // multicast
		{ip: "192.168.1.2", want: true},
		{ip: "10.0.0.5", want: true},
		{ip: "8.8.8.8", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.ip, func(t *testing.T) {
			if got := isUsableIP(net.ParseIP(tt.ip)); got != tt.want {
				t.Errorf("isUsableIP(%s) = %v, want %v", tt.ip, got, tt.want)
			}
		})
	}
}

func TestHostConfigured(t *testing.T) {
	got, err := Host("192.168.1.10")
	if err != nil {
		t.Fatalf("Host returned error: %v", err)
	}
	if got != "192.168.1.10" {
		t.Errorf("Host = %q, want configured host", got)
	}
}
