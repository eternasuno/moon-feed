package config_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/config"
)

const testPassword = "example password value"

func validEnv() map[string]string {
	return map[string]string{
		"APP_PASSWORD":   testPassword,
		"APP_URL":        "https://example.com",
		"RSS_URL":        "https://rss.example.com",
		"SESSION_SECRET": strings.Repeat("aB", 32),
	}
}

func TestLoadValid(t *testing.T) {
	tests := []struct {
		name         string
		env          map[string]string
		origin       string
		adminAddr    string
		dataDir      string
		allowPrivate bool
	}{
		{"defaults", nil, "https://example.com", "127.0.0.1:8080", ".data", false},
		{
			"overrides",
			map[string]string{
				"APP_URL":               "HTTP://[::1]:5173/",
				"PORT":                  "65535",
				"DATA_DIR":              "custom-data",
				"ALLOW_PRIVATE_NETWORK": "TRUE",
			},
			"http://[::1]:5173", "127.0.0.1:65535", "custom-data", true,
		},
		{"lowest port", map[string]string{"PORT": "1"}, "https://example.com", "127.0.0.1:1", ".data", false},
		{"HTTP default port", map[string]string{"APP_URL": "HTTP://Example.COM:80/"}, "http://example.com", "127.0.0.1:8080", ".data", false},
		{"HTTPS default port", map[string]string{"APP_URL": "https://Example.COM:0443"}, "https://example.com", "127.0.0.1:8080", ".data", false},
		{"HTTPS nondefault port", map[string]string{"APP_URL": "https://Example.COM:00080/"}, "https://example.com:80", "127.0.0.1:8080", ".data", false},
		{"HTTP nondefault port", map[string]string{"APP_URL": "http://Example.COM:443"}, "http://example.com:443", "127.0.0.1:8080", ".data", false},
		{"empty port", map[string]string{"APP_URL": "https://Example.COM:"}, "https://example.com", "127.0.0.1:8080", ".data", false},
		{"international hostname", map[string]string{"APP_URL": "https://BÜCHER.Example:443/"}, "https://xn--bcher-kva.example", "127.0.0.1:8080", ".data", false},
		{"hostname with underscore", map[string]string{"APP_URL": "https://RSS_Feed.Example/"}, "https://rss_feed.example", "127.0.0.1:8080", ".data", false},
		{"IPv6 default port", map[string]string{"APP_URL": "http://[2001:0DB8:0:0:0:0:0:1]:80/"}, "http://[2001:db8::1]", "127.0.0.1:8080", ".data", false},
		{"IPv6 nondefault port", map[string]string{"APP_URL": "https://[2001:DB8::1]:8443/"}, "https://[2001:db8::1]:8443", "127.0.0.1:8080", ".data", false},
		{"IPv4-mapped IPv6", map[string]string{"APP_URL": "https://[::FFFF:192.0.2.1]/"}, "https://[::ffff:c000:201]", "127.0.0.1:8080", ".data", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := validEnv()
			for name, value := range tt.env {
				env[name] = value
			}

			got, err := config.Load(func(name string) string { return env[name] })
			if err != nil {
				t.Fatal(err)
			}

			if got.AppURL == nil || got.AppURL.String() != tt.origin {
				t.Errorf("AppURL = %v, want %q", got.AppURL, tt.origin)
			}

			if got.AdminAddr != tt.adminAddr || got.DataDir != tt.dataDir || got.AllowPrivate != tt.allowPrivate {
				t.Errorf("AdminAddr, DataDir, AllowPrivate = %q, %q, %t; want %q, %q, %t",
					got.AdminAddr, got.DataDir, got.AllowPrivate, tt.adminAddr, tt.dataDir, tt.allowPrivate)
			}

			if got.Password != testPassword {
				t.Error("Password did not match")
			}

			if !bytes.Equal(got.SessionSecret, bytes.Repeat([]byte{0xab}, 32)) {
				t.Error("SessionSecret did not match decoded hex")
			}
		})
	}
}

func TestLoadListenAndRSSURL(t *testing.T) {
	tests := []struct {
		name                       string
		env                        map[string]string
		adminAddr, rssAddr, rssURL string
	}{
		{"defaults", nil, "127.0.0.1:8080", ":8081", "https://rss.example.com"},
		{"all IPv4 interfaces", map[string]string{"ADMIN_HOST": "0.0.0.0"}, "0.0.0.0:8080", ":8081", "https://rss.example.com"},
		{"private interface", map[string]string{"ADMIN_HOST": "192.168.1.10", "PORT": "9000"}, "192.168.1.10:9000", ":8081", "https://rss.example.com"},
		{"IPv6 interface", map[string]string{"ADMIN_HOST": "::1"}, "[::1]:8080", ":8081", "https://rss.example.com"},
		{"RSS overrides", map[string]string{"RSS_PORT": "8080", "PORT": "8081", "RSS_URL": "HTTPS://RSS.Example.com:443/"}, "127.0.0.1:8081", ":8080", "https://rss.example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := validEnv()
			for name, value := range tt.env {
				env[name] = value
			}

			got, err := config.Load(func(name string) string { return env[name] })
			if err != nil {
				t.Fatal(err)
			}

			if got.AdminAddr != tt.adminAddr || got.RSSAddr != tt.rssAddr || got.RSSURL == nil || got.RSSURL.String() != tt.rssURL {
				t.Errorf("AdminAddr, RSSAddr, RSSURL = %q, %q, %v; want %q, %q, %q",
					got.AdminAddr, got.RSSAddr, got.RSSURL, tt.adminAddr, tt.rssAddr, tt.rssURL)
			}
		})
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := []struct {
		name     string
		variable string
		value    string
	}{
		{"missing password", "APP_PASSWORD", ""},
		{"missing URL", "APP_URL", ""},
		{"relative URL", "APP_URL", "//example.com"},
		{"wrong scheme", "APP_URL", "ftp://example.com"},
		{"opaque URL", "APP_URL", "https:example.com"},
		{"missing host", "APP_URL", "https://:443"},
		{"malformed URL", "APP_URL", "https://[::1"},
		{"IPv6 URL with zone", "APP_URL", "https://[fe80::1%25eth0]"},
		{"URL port too large", "APP_URL", "https://example.com:65536"},
		{"URL credentials", "APP_URL", "https://user:password@example.com"},
		{"URL path", "APP_URL", "https://example.com/feed"},
		{"encoded URL path", "APP_URL", "https://example.com/%2f"},
		{"URL query", "APP_URL", "https://example.com/?key=value"},
		{"empty URL query", "APP_URL", "https://example.com?"},
		{"URL fragment", "APP_URL", "https://example.com/#rss"},
		{"empty URL fragment", "APP_URL", "https://example.com#"},
		{"missing secret", "SESSION_SECRET", ""},
		{"short secret", "SESSION_SECRET", strings.Repeat("a", 63)},
		{"long secret", "SESSION_SECRET", strings.Repeat("a", 66)},
		{"invalid hex secret", "SESSION_SECRET", strings.Repeat("z", 64)},
		{"zero port", "PORT", "0"},
		{"negative port", "PORT", "-1"},
		{"port too large", "PORT", "65536"},
		{"non-numeric port", "PORT", "http"},
		{"missing RSS URL", "RSS_URL", ""},
		{"RSS URL path", "RSS_URL", "https://example.com/rss"},
		{"zero RSS port", "RSS_PORT", "0"},
		{"RSS port too large", "RSS_PORT", "65536"},
		{"RSS port equals admin port", "RSS_PORT", "8080"},
		{"admin hostname", "ADMIN_HOST", "localhost"},
		{"admin host with port", "ADMIN_HOST", "127.0.0.1:8080"},
		{"invalid private network flag", "ALLOW_PRIVATE_NETWORK", "yes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := validEnv()
			env[tt.variable] = tt.value
			_, err := config.Load(func(name string) string { return env[name] })
			if err == nil || !strings.Contains(err.Error(), tt.variable) {
				t.Fatalf("expected an error naming %s", tt.variable)
			}

			for _, variable := range []string{"APP_PASSWORD", "SESSION_SECRET"} {
				if value := env[variable]; value != "" && strings.Contains(err.Error(), value) {
					t.Errorf("error includes the value of %s", variable)
				}
			}
		})
	}
}

func TestLoadReportsEqualPortsWithInvalidHost(t *testing.T) {
	env := validEnv()
	env["ADMIN_HOST"], env["PORT"], env["RSS_PORT"] = "invalid", "9000", "9000"
	_, err := config.Load(func(name string) string { return env[name] })
	if err == nil || !strings.Contains(err.Error(), "ADMIN_HOST") || !strings.Contains(err.Error(), "RSS_PORT must differ") {
		t.Fatalf("expected ADMIN_HOST and equal port errors, got %v", err)
	}
}

func TestLoadJoinsErrors(t *testing.T) {
	env := map[string]string{"PORT": "invalid", "RSS_PORT": "invalid", "ADMIN_HOST": "invalid", "ALLOW_PRIVATE_NETWORK": "invalid"}
	_, err := config.Load(func(name string) string { return env[name] })
	if err == nil {
		t.Fatal("expected joined validation errors")
	}

	for _, variable := range []string{"APP_PASSWORD", "APP_URL", "RSS_URL", "SESSION_SECRET", "ADMIN_HOST", "PORT", "RSS_PORT", "ALLOW_PRIVATE_NETWORK"} {
		if !strings.Contains(err.Error(), variable) {
			t.Errorf("expected joined error to name %s", variable)
		}
	}
}
