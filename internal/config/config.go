package config

import (
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
)

// Config holds the validated environment settings for Moonfeed.
type Config struct {
	Password      string
	AppURL        *url.URL // Public origin of the admin UI and API.
	RSSURL        *url.URL // Public origin of the output feeds.
	AdminAddr     string   // Listen address of the admin UI and API.
	RSSAddr       string   // Listen address of the output feeds.
	DataDir       string
	SessionSecret []byte
	AllowPrivate  bool
}

// Load reads settings using getenv and reports all invalid variables together.
func Load(getenv func(string) string) (Config, error) {
	password := getenv("APP_PASSWORD")
	var passwordErr error
	if password == "" {
		passwordErr = errors.New("APP_PASSWORD is required")
	}

	appURL, appURLErr := parseOrigin("APP_URL", getenv("APP_URL"))
	rssURL, rssURLErr := parseOrigin("RSS_URL", getenv("RSS_URL"))
	secret, secretErr := parseSessionSecret(getenv("SESSION_SECRET"))
	adminAddr, rssAddr, listenErr := parseListen(getenv)
	allowPrivate, privateErr := parseAllowPrivate(getenv("ALLOW_PRIVATE_NETWORK"))
	if err := errors.Join(passwordErr, appURLErr, rssURLErr, secretErr, listenErr, privateErr); err != nil {
		return Config{}, err
	}

	dataDir := getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = ".data"
	}

	return Config{
		Password:      password,
		AppURL:        appURL,
		RSSURL:        rssURL,
		AdminAddr:     adminAddr,
		RSSAddr:       rssAddr,
		DataDir:       dataDir,
		SessionSecret: secret,
		AllowPrivate:  allowPrivate,
	}, nil
}

var originDomain = idna.New(
	idna.MapForLookup(),
	idna.StrictDomainName(false),
	idna.CheckHyphens(false),
	idna.BidiRule(),
)

func parseOrigin(name, raw string) (*url.URL, error) {
	invalidURL := errors.New(name + " must be an absolute HTTP or HTTPS origin with an optional trailing slash")
	parsed, err := url.Parse(raw)
	if err != nil || !isHTTPOrigin(parsed) || strings.ContainsAny(raw, "?#") {
		return nil, invalidURL
	}

	host, err := canonicalOriginHost(parsed)
	if err != nil {
		return nil, invalidURL
	}

	return &url.URL{Scheme: parsed.Scheme, Host: host}, nil
}

func canonicalOriginHost(parsed *url.URL) (string, error) {
	hostname, err := canonicalOriginHostname(parsed)
	if err != nil {
		return "", err
	}

	if port := parsed.Port(); port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil {
			return "", err
		}

		defaultPort := (parsed.Scheme == "http" && number == 80) || (parsed.Scheme == "https" && number == 443)
		if !defaultPort {
			return net.JoinHostPort(hostname, strconv.FormatUint(number, 10)), nil
		}
	}

	if strings.HasPrefix(parsed.Host, "[") {
		return "[" + hostname + "]", nil
	}

	return hostname, nil
}

func canonicalOriginHostname(parsed *url.URL) (string, error) {
	hostname := parsed.Hostname()
	if strings.HasPrefix(parsed.Host, "[") {
		ip, err := netip.ParseAddr(hostname)
		if err != nil || !ip.Is6() || ip.Zone() != "" {
			return "", errors.New("invalid IPv6 origin hostname")
		}

		if ip.Is4In6() {
			bytes := ip.As16()
			high := uint64(bytes[12])<<8 | uint64(bytes[13])
			low := uint64(bytes[14])<<8 | uint64(bytes[15])

			return "::ffff:" + strconv.FormatUint(high, 16) + ":" + strconv.FormatUint(low, 16), nil
		}

		return ip.String(), nil
	}

	ascii, err := originDomain.ToASCII(hostname)
	if err != nil || ascii == "" || strings.ContainsAny(ascii, "\x00\t\n\r #%/:<>?@[\\]^|") {
		return "", errors.New("invalid origin hostname")
	}

	return ascii, nil
}

func isHTTPOrigin(parsed *url.URL) bool {
	isHTTP := parsed.Scheme == "http" || parsed.Scheme == "https"
	path := parsed.EscapedPath()

	return isHTTP && parsed.Hostname() != "" && parsed.User == nil && (path == "" || path == "/")
}

func parseSessionSecret(raw string) ([]byte, error) {
	invalidSecret := errors.New("SESSION_SECRET must be 64 hexadecimal characters")
	if len(raw) != 64 {
		return nil, invalidSecret
	}

	secret, err := hex.DecodeString(raw)
	if err != nil {
		return nil, invalidSecret
	}

	return secret, nil
}

// parseListen returns the admin address on ADMIN_HOST and the RSS address on all interfaces.
func parseListen(getenv func(string) string) (adminAddr, rssAddr string, err error) {
	host, hostErr := parseAdminHost(getenv("ADMIN_HOST"))
	adminPort, adminErr := parsePort("PORT", getenv("PORT"), 8080)
	rssPort, rssErr := parsePort("RSS_PORT", getenv("RSS_PORT"), 8081)
	var sameErr error
	if adminErr == nil && rssErr == nil && adminPort == rssPort {
		sameErr = errors.New("RSS_PORT must differ from PORT")
	}

	if err := errors.Join(hostErr, adminErr, rssErr, sameErr); err != nil {
		return "", "", err
	}

	return net.JoinHostPort(host, strconv.Itoa(adminPort)), ":" + strconv.Itoa(rssPort), nil
}

func parseAdminHost(raw string) (string, error) {
	if raw == "" {
		return "127.0.0.1", nil
	}

	ip, err := netip.ParseAddr(raw)
	if err != nil {
		return "", errors.New("ADMIN_HOST must be an IP address")
	}

	return ip.String(), nil
}

func parsePort(name, raw string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}

	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, errors.New(name + " must be an integer from 1 to 65535")
	}

	return port, nil
}

func parseAllowPrivate(raw string) (bool, error) {
	if raw == "" {
		return false, nil
	}

	allowPrivate, err := strconv.ParseBool(raw)
	if err != nil {
		return false, errors.New("ALLOW_PRIVATE_NETWORK must be a boolean")
	}

	return allowPrivate, nil
}
