package netguard

import (
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestIsForbidden(t *testing.T) {
	cases := []struct {
		ip        string
		forbidden bool
	}{
		{"127.2.3.4", true},
		{"::ffff:127.0.0.1", true},
		{"10.1.2.3", true},
		{"172.16.0.1", true},
		{"192.168.1.1", true},
		{"100.64.0.1", true},
		{"169.254.1.1", true},
		{"fe80::1", true},
		{"fc00::1", true},
		{"fd00::1%eth0", true},
		{"::1", true},
		{"0.0.0.0", true},
		{"0.1.2.3", true},
		{"::", true},
		{"224.0.0.1", true},
		{"ff02::1%eth0", true},
		{"ff05::1", true},
		{"255.255.255.255", true},
		{"192.0.2.1", true},
		{"198.51.100.1", true},
		{"203.0.113.1", true},
		{"2001:db8::1", true},
		{"8.8.8.8", false},
		{"::ffff:8.8.8.8", false},
		{"2606:4700::1", false},
	}
	for _, tc := range cases {
		t.Run(tc.ip, func(t *testing.T) {
			if got := IsForbidden(netip.MustParseAddr(tc.ip)); got != tc.forbidden {
				t.Errorf("IsForbidden(%s) = %t, want %t", tc.ip, got, tc.forbidden)
			}
		})
	}
}

func TestCheckDialAddress(t *testing.T) {
	if err := checkDialAddress("tcp", "[2606:4700::1]:443", nil); err != nil {
		t.Errorf("public dial error = %v, want nil", err)
	}

	if err := checkDialAddress("tcp", "not an address", nil); err == nil || !strings.Contains(err.Error(), "parse dial address") {
		t.Errorf("malformed dial error = %v, want a parse dial address error", err)
	}
}

func TestCheckHostLiteral(t *testing.T) {
	if err := CheckHost(t.Context(), "2606:4700::1"); err != nil {
		t.Errorf("public literal error = %v, want nil", err)
	}

	if err := CheckHost(t.Context(), "10.0.0.1"); !errors.Is(err, ErrForbiddenAddress) {
		t.Errorf("private literal error = %v, want ErrForbiddenAddress", err)
	}
}

func TestNewDialer(t *testing.T) {
	control := newDialer(false).Control
	if control == nil {
		t.Fatal("newDialer(false).Control is nil")
	}

	if err := control("tcp", "127.0.0.1:80", nil); !errors.Is(err, ErrForbiddenAddress) {
		t.Errorf("newDialer(false).Control error = %v, want ErrForbiddenAddress", err)
	}

	if newDialer(true).Control != nil {
		t.Error("newDialer(true).Control is set, want nil")
	}
}

func TestCheckRedirect(t *testing.T) {
	checkRedirect := NewClient(true).CheckRedirect
	if checkRedirect == nil {
		t.Fatal("NewClient(true).CheckRedirect is nil")
	}

	previous := &http.Request{URL: &url.URL{Scheme: "https", Host: "example.org", Path: "/start"}}
	via := []*http.Request{previous, previous, previous, previous, previous, previous}
	cases := []struct {
		name   string
		scheme string
		count  int
		want   string
	}{
		{"allow fifth HTTP redirect", "http", 5, ""},
		{"allow fifth HTTPS redirect", "https", 5, ""},
		{"reject sixth redirect", "https", 6, "redirect limit"},
		{"reject FTP redirect", "ftp", 1, "redirect scheme"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := &http.Request{URL: &url.URL{Scheme: tc.scheme, Host: "example.org", Path: "/next"}}
			err := checkRedirect(req, via[:tc.count])
			if tc.want == "" {
				if err != nil {
					t.Errorf("CheckRedirect() = %v, want nil", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("CheckRedirect() = %v, want an error containing %q", err, tc.want)
			}
		})
	}
}
