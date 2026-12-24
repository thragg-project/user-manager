-- name: FindIdentity :one
SELECT p.* FROM external_identities i JOIN principals p ON p.id=i.principal_id
WHERE i.identity_source=$1 AND i.external_subject=$2 FOR SHARE OF p;

-- name: ClaimIdentity :execrows
INSERT INTO external_identities(identity_source,external_subject,principal_id)
VALUES ($1,$2,$3) ON CONFLICT (identity_source,external_subject) DO NOTHING;

-- name: InsertPrincipal :one
INSERT INTO principals(id,kind) VALUES ($1,$2) RETURNING *;

-- name: CreateProfile :exec
WITH profile AS (INSERT INTO profiles(principal_id) VALUES ($1) RETURNING principal_id)
INSERT INTO preferences(principal_id) SELECT principal_id FROM profile;

-- name: Initialize :exec
UPDATE profiles SET display_name=$2,avatar_url=$3,verified_email=$4,initialized_at=now()
WHERE principal_id=$1 AND initialized_at IS NULL;

-- name: Profile :one
SELECT p.display_name,p.avatar_url,p.verified_email,s.locale,s.timezone,s.theme
FROM profiles p JOIN preferences s USING(principal_id) WHERE p.principal_id=$1;

-- name: UpdatePreferences :one
UPDATE preferences SET
    locale=coalesce(sqlc.narg(locale)::text,locale),
    timezone=coalesce(sqlc.narg(timezone)::text,timezone),
    theme=coalesce(sqlc.narg(theme)::text,theme)
WHERE principal_id=sqlc.arg(principal_id) RETURNING *;

-- name: SetEnabled :one
UPDATE principals SET enabled=$2 WHERE id=$1 RETURNING *;

-- name: Audit :exec
INSERT INTO principal_audit(actor_id,principal_id,operation) VALUES ($1,$2,$3);

-- name: EmailCandidates :many
SELECT p.principal_id FROM profiles p JOIN principals u ON u.id=p.principal_id
WHERE u.enabled AND p.verified_email <> '' AND lower(p.verified_email)=lower(sqlc.arg(email)::text)
AND p.principal_id > sqlc.arg(after_id)::uuid ORDER BY p.principal_id LIMIT 100;

-- name: Cards :many
SELECT p.principal_id,p.display_name,p.avatar_url
FROM profiles p JOIN principals u ON u.id=p.principal_id
WHERE p.principal_id = ANY(sqlc.arg(ids)::uuid[]) AND u.enabled
ORDER BY p.principal_id;

-- name: IdentityOf :one
SELECT identity_source,external_subject FROM external_identities
WHERE principal_id=$1 ORDER BY identity_source,external_subject LIMIT 1;
