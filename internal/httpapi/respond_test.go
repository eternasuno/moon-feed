package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSON(t *testing.T) {
	const body = `{"value":"ok"}`
	atLimit := body + strings.Repeat(" ", (1<<20)-len(body))
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{name: "whitespace at limit", body: atLimit},
		{name: "duplicate member", body: `{"value":"first","value":"second"}`, want: `invalid JSON body: jsontext: duplicate object member name "value"`},
		{name: "second value", body: body + ` {}`, want: "invalid JSON body: trailing data"},
		{name: "stray closing bracket", body: body + `]`, want: "invalid JSON body: trailing data"},
		{name: "over limit with whitespace", body: atLimit + " ", want: "invalid JSON body: trailing data"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			var dst struct {
				Value string `json:"value"`
			}
			err := decodeJSON(httptest.NewRecorder(), r, &dst, maxBodyBytes)
			if tc.want != "" {
				if err == nil || err.Error() != tc.want {
					t.Fatalf("decodeJSON error = %v, want %q", err, tc.want)
				}

				return
			}

			if err != nil || dst.Value != "ok" {
				t.Fatalf("decodeJSON got value %q and error %v", dst.Value, err)
			}
		})
	}
}
