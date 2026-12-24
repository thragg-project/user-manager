package services

import (
	"testing"

	"github.com/thragg-project/user-manager/internal/core"
)

func TestIAMAttributes(t *testing.T) {
	for _, test := range []struct {
		input Attributes
		want  core.Profile
	}{
		{Attributes{Name: " Ada ", Email: "unverified@example.org", Picture: "http://example.org/a"}, core.Profile{DisplayName: "Ada"}},
		{Attributes{Email: "Ada <ada@example.org>", EmailVerified: true, Picture: "file:///tmp/avatar"}, core.Profile{}},
		{Attributes{Email: "ada@example.org", EmailVerified: true, Picture: "https://example.org/a"}, core.Profile{VerifiedEmail: "ada@example.org", AvatarURL: "https://example.org/a"}},
	} {
		if got := test.input.profile(); got != test.want {
			t.Errorf("got %+v, want %+v", got, test.want)
		}
	}
}
