-- +goose Up
CREATE TABLE principals (
    id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
    kind text NOT NULL CHECK (kind IN ('human', 'machine')),
    enabled boolean NOT NULL DEFAULT true
);

-- Reserve the identity before inserting its principal. A concurrent loser
-- waits on the unique key and never creates an orphan principal.
CREATE TABLE external_identities (
    identity_source text NOT NULL CHECK (length(identity_source) BETWEEN 1 AND 128),
    external_subject text NOT NULL CHECK (length(external_subject) BETWEEN 1 AND 512),
    principal_id uuid NOT NULL REFERENCES principals DEFERRABLE INITIALLY DEFERRED,
    PRIMARY KEY (identity_source, external_subject)
);
CREATE INDEX identities_principal ON external_identities(principal_id);

CREATE TABLE profiles (
    principal_id uuid PRIMARY KEY REFERENCES principals,
    display_name text NOT NULL DEFAULT '',
    avatar_url text NOT NULL DEFAULT '',
    verified_email text NOT NULL DEFAULT '',
    initialized_at timestamptz
);
CREATE INDEX profiles_email ON profiles(lower(verified_email), principal_id)
    WHERE verified_email <> '';

CREATE TABLE preferences (
    principal_id uuid PRIMARY KEY REFERENCES profiles,
    locale text NOT NULL DEFAULT 'auto' CHECK (locale IN ('auto','ru','en')),
    timezone text NOT NULL DEFAULT 'auto',
    theme text NOT NULL DEFAULT 'system' CHECK (theme IN ('system','dark','light'))
);

CREATE TABLE principal_audit (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_id uuid NOT NULL REFERENCES principals,
    principal_id uuid NOT NULL REFERENCES principals,
    operation text NOT NULL CHECK (operation IN ('created','enabled','disabled')),
    occurred_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE principal_audit, preferences, profiles, external_identities, principals;
