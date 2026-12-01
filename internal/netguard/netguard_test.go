package netguard_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/netguard"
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
			if got := netguard.IsForbidden(netip.MustParseAddr(tc.ip)); got != tc.forbidden {
				t.Errorf("IsForbidden(%s) = %t, want %t", tc.ip, got, tc.forbidden)
			}
		})
	}
}

func TestClientLoopback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	restricted := netguard.NewClient(false)
	defer restricted.CloseIdleConnections()
	resp, err := restricted.Get(server.URL)
	if resp != nil {
		resp.Body.Close()
	}

	if !errors.Is(err, netguard.ErrForbiddenAddress) {
		t.Fatalf("restricted Get error = %v, want ErrForbiddenAddress", err)
	}

	allowed := netguard.NewClient(true)
	defer allowed.CloseIdleConnections()
	resp, err = allowed.Get(server.URL)
	if err != nil {
		t.Fatalf("allowPrivate Get: %v", err)
	}

	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusNoContent)
	}
}

func TestClientRedirectLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remaining, err := strconv.Atoi(r.URL.Path[1:])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		if remaining == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		http.Redirect(w, r, fmt.Sprintf("/%d", remaining-1), http.StatusFound)
	}))
	defer server.Close()

	client := netguard.NewClient(true)
	defer client.CloseIdleConnections()
	resp, err := client.Get(server.URL + "/5")
	if err != nil {
		t.Fatalf("Get with five redirects: %v", err)
	}

	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("status after five redirects = %d, want %d", resp.StatusCode, http.StatusNoContent)
	}

	resp, err = client.Get(server.URL + "/6")
	if err == nil {
		resp.Body.Close()
		t.Fatal("Get followed six redirects")
	}

	if !strings.Contains(err.Error(), "redirect limit") {
		t.Errorf("Get with six redirects error = %v, want a redirect limit error", err)
	}
}

func TestClientRedirectScheme(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "ftp://example.com/file", http.StatusFound)
	}))
	defer server.Close()

	client := netguard.NewClient(true)
	defer client.CloseIdleConnections()
	resp, err := client.Get(server.URL)
	if err == nil {
		resp.Body.Close()
		t.Fatal("Get followed an FTP redirect")
	}

	// Require a policy error so the transport's generic protocol error cannot pass this test.
	if !strings.Contains(err.Error(), "redirect scheme") {
		t.Errorf("Get with FTP redirect error = %v, want a redirect scheme error", err)
	}
}
