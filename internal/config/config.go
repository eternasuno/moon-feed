package config

import (
	"encoding/hex"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// Config holds the validated environment settings for Moonfeed.
type Config struct {
	Password      string
	AppURL        *url.URL
	Port          int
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

	appURL, urlErr := parseAppURL(getenv("APP_URL"))
	secret, secretErr := parseSessionSecret(getenv("SESSION_SECRET"))
	port, portErr := parsePort(getenv("PORT"))
	allowPrivate, privateErr := parseAllowPrivate(getenv("ALLOW_PRIVATE_NETWORK"))
	if err := errors.Join(passwordErr, urlErr, secretErr, portErr, privateErr); err != nil {
		return Config{}, err
	}

	dataDir := getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = ".data"
	}

	return Config{
		Password:      password,
		AppURL:        appURL,
		Port:          port,
		DataDir:       dataDir,
		SessionSecret: secret,
		AllowPrivate:  allowPrivate,
	}, nil
}

func parseAppURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil || !isHTTPOrigin(parsed) || strings.ContainsAny(raw, "?#") {
		return nil, errors.New("APP_URL must be an absolute HTTP or HTTPS origin with an optional trailing slash")
	}

	return &url.URL{Scheme: parsed.Scheme, Host: parsed.Host}, nil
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

func parsePort(raw string) (int, error) {
	if raw == "" {
		return 8080, nil
	}

	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, errors.New("PORT must be an integer from 1 to 65535")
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
