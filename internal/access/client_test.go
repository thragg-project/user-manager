package access

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	apperrors "github.com/thragg-project/user-manager/internal/errors"
)

func TestCheckFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   error
	}{
		{200, `{"allowed":true}`, nil},
		{200, `{"allowed":false}`, apperrors.ErrDenied},
		{200, `{"allowed":true}{}`, apperrors.ErrAccessUnavailable},
		{200, `{}`, apperrors.ErrAccessUnavailable},
		{200, `null`, apperrors.ErrAccessUnavailable},
		{403, `{"allowed":true}`, apperrors.ErrDenied},
		{500, `{"allowed":true}`, apperrors.ErrAccessUnavailable},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		client, err := New(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		err = client.Check(t.Context(), uuid.New(), uuid.New(), "organization.users.search")
		srv.Close()
		if !errors.Is(err, tc.want) {
			t.Fatalf("response %d %q: got %v want %v", tc.status, tc.body, err, tc.want)
		}
	}
}
