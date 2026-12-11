package apitoken_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apitoken"
	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/store"
)

func newService(t *testing.T) (*apitoken.Service, *clock.Fake) {
	t.Helper()
	db, err := store.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	fake := clock.NewFake(time.Unix(1_700_000_000, 0))
	entropy := make([]byte, 32*(apitoken.MaxTokens+1))
	for i := range apitoken.MaxTokens + 1 {
		entropy[32*i+31] = byte(i)
	}

	return &apitoken.Service{DB: db, Clock: fake, NewID: ids.Sequence(), Rand: bytes.NewReader(entropy)}, fake
}

func create(t *testing.T, service *apitoken.Service, name string, expiresAt *int64) apitoken.Created {
	t.Helper()
	created, err := service.Create(t.Context(), apitoken.CreateInput{Name: name, ExpiresAt: expiresAt})
	if err != nil {
		t.Fatal(err)
	}

	return created
}

func list(t *testing.T, service *apitoken.Service) []apitoken.Token {
	t.Helper()
	tokens, err := service.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return tokens
}

func requireValidation(t *testing.T, err error, field, message string) {
	t.Helper()
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != apperr.CodeValidation || appErr.Field != field || appErr.Message != message {
		t.Fatalf("error = %v, want validation for %q with message %q", err, field, message)
	}
}

func TestCreateToken(t *testing.T) {
	service, fake := newService(t)
	created := create(t, service, "  Example  ", nil)
	encoded, prefixed := strings.CutPrefix(created.Secret, "mft_")
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if !prefixed || len(created.Secret) != 47 || err != nil || len(raw) != 32 {
		t.Fatal("expected a 47-character token with 32 encoded random bytes and the mft_ prefix")
	}

	if created.Hint != created.Secret[43:] || created.Name != "Example" || created.CreatedAt != fake.Now().UnixMilli() ||
		created.ExpiresAt != nil || created.LastUsedAt != nil || created.Expired {
		t.Fatalf("unexpected creation metadata: %+v", created.Token)
	}

	var storedHash string
	if err := service.DB.Read.QueryRowContext(t.Context(), `SELECT token_hash FROM api_tokens WHERE id = ?`, created.ID).
		Scan(&storedHash); err != nil {
		t.Fatal(err)
	}

	if storedHash != fmt.Sprintf("%x", sha256.Sum256([]byte(created.Secret))) {
		t.Fatal("stored hash does not match the lowercase SHA-256 of the full token")
	}

	tokens := list(t, service)
	if len(tokens) != 1 || tokens[0] != created.Token {
		t.Fatalf("list = %+v, want %+v", tokens, created.Token)
	}

	payload, err := json.Marshal(tokens)
	if err != nil || bytes.Contains(payload, []byte(created.Secret)) || bytes.Contains(payload, []byte(`"token"`)) {
		t.Fatal("token list must serialize without plaintext tokens")
	}
}

func TestCreateValidatesName(t *testing.T) {
	for _, tc := range []struct {
		label, name, message string
	}{
		{"blank", "", "is required"},
		{"whitespace", " \t\u2003", "is required"},
		{"too long", strings.Repeat("界", 65), "must be at most 64 characters"},
		{"64 code points", strings.Repeat("界", 64), ""},
		{"embedded control", "a\tb", "must not contain control characters"},
		{"delete control", "a\x7fb", "must not contain control characters"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			service, _ := newService(t)
			created, err := service.Create(t.Context(), apitoken.CreateInput{Name: tc.name})
			if tc.message != "" {
				requireValidation(t, err, "name", tc.message)

				return
			}

			if err != nil || created.Name != tc.name {
				t.Fatalf("name = %q, error = %v, want %q", created.Name, err, tc.name)
			}
		})
	}
}

func TestCreateRejectsNonFutureExpiry(t *testing.T) {
	service, fake := newService(t)
	now := fake.Now().UnixMilli()
	for _, expiry := range []int64{now - 1, now} {
		_, err := service.Create(t.Context(), apitoken.CreateInput{Name: "Example", ExpiresAt: &expiry})
		requireValidation(t, err, "expires_at", "must be in the future")
	}
}

func TestCreateExpiryUpperBound(t *testing.T) {
	service, _ := newService(t)
	maxExpiry := time.Date(9999, time.December, 31, 23, 59, 59, 999_000_000, time.UTC).UnixMilli()
	created := create(t, service, "Example", &maxExpiry)
	if created.ExpiresAt == nil || *created.ExpiresAt != maxExpiry {
		t.Fatalf("creation did not preserve the maximum expiry: %+v", created.Token)
	}

	tooLate := maxExpiry + 1
	_, err := service.Create(t.Context(), apitoken.CreateInput{Name: "Example", ExpiresAt: &tooLate})
	requireValidation(t, err, "expires_at", "must be before the year 10000")
}

func TestCreateLimitIncludesExpiredTokens(t *testing.T) {
	service, fake := newService(t)
	expiry := fake.Now().UnixMilli() + 1
	for range apitoken.MaxTokens {
		create(t, service, "Example", &expiry)
	}

	fake.Advance(time.Millisecond)
	_, err := service.Create(t.Context(), apitoken.CreateInput{Name: "Over limit"})
	requireValidation(t, err, "", "at most 20 tokens; delete one first")
	if tokens := list(t, service); len(tokens) != apitoken.MaxTokens {
		t.Fatalf("got %d tokens, want %d", len(tokens), apitoken.MaxTokens)
	}
}

func TestListOrdersTokensAndComputesExpiry(t *testing.T) {
	service, fake := newService(t)
	if tokens := list(t, service); tokens == nil || len(tokens) != 0 {
		t.Fatalf("list = %#v, want non-nil empty slice", tokens)
	}

	expiry := fake.Now().UnixMilli() + 2
	first := create(t, service, "First", &expiry)
	second := create(t, service, "Second at same time", nil)
	fake.Advance(time.Millisecond)
	third := create(t, service, "Newest", nil)
	fake.Advance(time.Millisecond)
	tokens := list(t, service)
	wantIDs := []string{third.ID, second.ID, first.ID}
	if len(tokens) != len(wantIDs) {
		t.Fatalf("got %d tokens, want %d", len(tokens), len(wantIDs))
	}

	for i, token := range tokens {
		if token.ID != wantIDs[i] || token.Expired != (token.ID == first.ID) {
			t.Errorf("position %d: got %+v, want id %s and expired %t", i, token, wantIDs[i], i == 2)
		}
	}
}

func TestDeleteRevokesToken(t *testing.T) {
	service, _ := newService(t)
	created := create(t, service, "Example", nil)
	if err := service.Delete(t.Context(), created.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Authenticate(t.Context(), created.Secret); !errors.Is(err, apitoken.ErrUnauthorized) {
		t.Fatalf("authenticate deleted token: %v, want unauthorized", err)
	}

	if err := service.Delete(t.Context(), created.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("delete missing token: %v, want not found", err)
	}
}

func TestAuthenticateRejectsMalformedOrUnknownToken(t *testing.T) {
	withoutDB := &apitoken.Service{}
	for _, malformed := range []string{"mft_short", "bad_" + strings.Repeat("A", 43)} {
		if _, err := withoutDB.Authenticate(t.Context(), malformed); !errors.Is(err, apitoken.ErrUnauthorized) {
			t.Fatalf("authenticate malformed token: %v, want unauthorized", err)
		}
	}

	service, _ := newService(t)
	if _, err := service.Authenticate(t.Context(), "mft_"+strings.Repeat("A", 43)); !errors.Is(err, apitoken.ErrUnauthorized) {
		t.Fatalf("authenticate unknown token: %v, want unauthorized", err)
	}
}

func TestAuthenticateExpiryBoundary(t *testing.T) {
	service, fake := newService(t)
	expiry := fake.Now().UnixMilli() + 2
	created := create(t, service, "Example", &expiry)
	fake.Advance(time.Millisecond)
	if token, err := service.Authenticate(t.Context(), created.Secret); err != nil || token.ID != created.ID || token.Expired {
		t.Fatalf("authenticate before expiry: %+v, %v", token, err)
	}

	fake.Advance(time.Millisecond)
	if _, err := service.Authenticate(t.Context(), created.Secret); !errors.Is(err, apitoken.ErrUnauthorized) {
		t.Fatalf("authenticate at expiry: %v, want unauthorized", err)
	}
}

func TestAuthenticateThrottlesLastUsed(t *testing.T) {
	service, fake := newService(t)
	created := create(t, service, "Example", nil)
	firstUse := fake.Now().UnixMilli()
	for _, step := range []struct {
		advance time.Duration
		want    int64
	}{
		{0, firstUse},
		{59 * time.Second, firstUse},
		{time.Second, firstUse + 60_000},
	} {
		fake.Advance(step.advance)
		token, err := service.Authenticate(t.Context(), created.Secret)
		if err != nil || token.LastUsedAt == nil || *token.LastUsedAt != step.want {
			t.Fatalf("authenticate at %d: last_used_at = %v, error = %v, want %d", fake.Now().UnixMilli(), token.LastUsedAt, err, step.want)
		}

		tokens := list(t, service)
		if len(tokens) != 1 || tokens[0].LastUsedAt == nil || *tokens[0].LastUsedAt != step.want {
			t.Fatalf("list at %d: %+v, want one token last used at %d", fake.Now().UnixMilli(), tokens, step.want)
		}
	}
}

func TestCreateRandomReadFailure(t *testing.T) {
	service, _ := newService(t)
	service.Rand = bytes.NewReader([]byte{1})
	if _, err := service.Create(t.Context(), apitoken.CreateInput{Name: "Example"}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("create with insufficient random bytes: %v, want unexpected EOF", err)
	}

	if tokens := list(t, service); len(tokens) != 0 {
		t.Fatalf("got %d tokens after failed creation, want 0", len(tokens))
	}
}
