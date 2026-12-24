//go:build integration

package integration

import (
	"errors"
	"sync"
	"testing"

	"github.com/thragg-project/user-manager/internal/core"
	apperrors "github.com/thragg-project/user-manager/internal/errors"
	"github.com/thragg-project/user-manager/internal/services"
)

func TestProvisioning(t *testing.T) {
	s, db := setup(t)
	ctx := t.Context()
	user := core.Identity{IdentitySource: "test", ExternalSubject: "first", Kind: "human"}
	const N = 32
	var wg sync.WaitGroup
	var subjects [N]core.Principal
	for i := range N {
		wg.Go(func() {
			p, err := s.Resolve(
				ctx,
				user,
				&services.Attributes{
					Name:          "First",
					Email:         "first@example.org",
					EmailVerified: true,
				},
			)
			if err != nil {
				t.Error(err)
			}
			subjects[i] = p
		})
	}
	wg.Wait()
	p := subjects[0]
	for _, v := range subjects {
		if v.ID != p.ID || !v.Enabled {
			t.Fatalf("inconsistent concurrent JIT: %+v", v)
		}
	}
	var n, events int
	must(t, db.QueryRow(ctx, `SELECT (SELECT count(*) FROM principals), count(*) FROM outbox
 WHERE aggregate_type='principal' AND event_type='created' AND aggregate_id=$1
 AND (payload #>> '{}')::jsonb->>'principal_id'=$1 AND published_at IS NULL`, p.ID.String()).Scan(&n, &events))
	if n != 1 || events != 1 {
		t.Fatalf("principals=%d events=%d", n, events)
	}
	admin, err := s.Resolve(ctx, adminIdentity, nil)
	must(t, err)
	machine := core.Identity{IdentitySource: "test", ExternalSubject: "robot", Kind: "machine"}
	if _, err = s.Register(ctx, p, machine); !errors.Is(err, apperrors.ErrDenied) {
		t.Fatal(err)
	}
	bot, err := s.Register(ctx, admin, machine)
	must(t, err)
	got, err := s.Resolve(ctx, machine, nil)
	must(t, err)
	if bot.ID != got.ID {
		t.Fatal("JIT did not reuse pre-registered principal")
	}
	must(t, db.QueryRow(ctx, "SELECT count(*) FROM outbox").Scan(&events))
	if events != 2 {
		t.Fatalf("got %d events, expected only two humans", events)
	}
	machine.Kind = "human"
	if _, err = s.Resolve(ctx, machine, nil); !errors.Is(err, apperrors.ErrDenied) {
		t.Fatal("kind change accepted")
	}
	_, err = s.SetPrincipal(ctx, admin, p.ID, false)
	must(t, err)
	if _, err = s.Resolve(
		ctx,
		user,
		&services.Attributes{Name: "First", Email: "first@example.org", EmailVerified: true},
	); !errors.Is(
		err,
		apperrors.ErrDenied,
	) {
		t.Fatal("JIT re-enabled principal")
	}
	user.IdentitySource = "second"
	other, err := s.Resolve(
		ctx,
		user,
		&services.Attributes{Name: "First", Email: "first@example.org", EmailVerified: true},
	)
	must(t, err)
	if other.ID == p.ID {
		t.Fatal("identity sources mixed")
	}
	_, err = db.Exec(ctx, "DROP TABLE outbox")
	must(t, err)
	user.ExternalSubject = "rollback"
	if _, err = s.Resolve(
		ctx,
		user,
		&services.Attributes{Name: "First", Email: "first@example.org", EmailVerified: true},
	); err == nil {
		t.Fatal("outbox failure ignored")
	}
	must(
		t,
		db.QueryRow(ctx, "SELECT count(*) FROM external_identities WHERE external_subject='rollback'").
			Scan(&n),
	)
	if n != 0 {
		t.Fatal("principal committed without event")
	}
}

func TestFirstLoginAndPreferences(t *testing.T) {
	s, db := setup(t)
	ctx := t.Context()
	admin, err := s.Resolve(ctx, adminIdentity, nil)
	must(t, err)
	i := core.Identity{IdentitySource: "test", ExternalSubject: "person", Kind: "human"}
	p, err := s.Register(ctx, admin, i)
	must(t, err)
	profile, err := s.Me(ctx, p)
	must(t, err)
	if profile.Profile.DisplayName != "" || profile.Preferences.Theme != "system" ||
		profile.PlatformAdmin {
		t.Fatal(profile)
	}
	attrs := &services.Attributes{
		Name:          "Ada",
		Picture:       "https://example.org/avatar",
		Email:         "ada@example.org",
		EmailVerified: true,
	}
	login, err := s.Resolve(ctx, i, attrs)
	must(t, err)
	if login.ID != p.ID {
		t.Fatal("identity changed")
	}
	theme := "dark"
	_, err = s.Update(ctx, p, core.Changes{Theme: &theme})
	must(t, err)
	attrs.Name = "Other"
	attrs.Email = "another@example.org"
	_, err = s.Resolve(ctx, i, attrs)
	must(t, err)
	profile, err = s.Me(ctx, p)
	must(t, err)
	if profile.Profile.DisplayName != "Ada" || profile.Profile.VerifiedEmail != "ada@example.org" ||
		profile.Preferences.Theme != "dark" {
		t.Fatal("first import overwritten")
	}
	_, err = s.SetPrincipal(ctx, admin, p.ID, false)
	must(t, err)
	re, err := s.Register(ctx, admin, i)
	must(t, err)
	if re.Enabled {
		t.Fatal("administrative registration reenabled a principal")
	}
	var count int
	must(
		t,
		db.QueryRow(ctx, "SELECT count(*) FROM principal_audit WHERE actor_id=$1 AND principal_id=$2", admin.ID, p.ID).
			Scan(&count),
	)
	if count != 2 {
		t.Fatalf("wrong audit count %d", count)
	}
}

func TestMachine(t *testing.T) {
	s, _ := setup(t)
	p, err := s.Resolve(
		t.Context(),
		core.Identity{IdentitySource: "test", ExternalSubject: "service", Kind: "machine"},
		nil,
	)
	must(t, err)
	m, err := s.Me(t.Context(), p)
	must(t, err)
	if m.Profile != nil || m.Preferences != nil || m.PlatformAdmin {
		t.Fatal(m)
	}
	if _, err = s.Update(t.Context(), p, core.Changes{}); !errors.Is(err, apperrors.ErrDenied) {
		t.Fatal(err)
	}
}
