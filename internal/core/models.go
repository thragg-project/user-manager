package core

import "github.com/google/uuid"

const (
	Human   = "human"
	Machine = "machine"
)

type Identity struct {
	IdentitySource  string `json:"identity_source"`
	ExternalSubject string `json:"external_subject"`
	Kind            string `json:"kind"`
}

type Principal struct {
	Identity
	ID      uuid.UUID `json:"id"`
	Enabled bool      `json:"enabled"`
}

type Profile struct {
	DisplayName   string `json:"display_name,omitempty"`
	AvatarURL     string `json:"avatar_url,omitempty"`
	VerifiedEmail string `json:"verified_email,omitempty"`
}

type Preferences struct {
	Locale   string `json:"locale"`
	Timezone string `json:"timezone"`
	Theme    string `json:"theme"`
}

type Changes struct {
	Locale   *string
	Timezone *string
	Theme    *string
}

type Me struct {
	PrincipalID   uuid.UUID    `json:"principal_id"`
	Kind          string       `json:"kind"`
	PlatformAdmin bool         `json:"platform_admin"`
	Profile       *Profile     `json:"profile,omitempty"`
	Preferences   *Preferences `json:"preferences,omitempty"`
}

type Card struct {
	PrincipalID uuid.UUID `json:"principal_id"`
	DisplayName string    `json:"display_name,omitempty"`
	AvatarURL   string    `json:"avatar_url,omitempty"`
}
