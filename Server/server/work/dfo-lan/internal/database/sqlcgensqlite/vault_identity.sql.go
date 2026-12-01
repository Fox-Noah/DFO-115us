// SQLite access for sql/sqlite/queries/vault_identity.sql, using the existing
// sqlc parameter shape. Regenerate with the repository's sqlc v1.31.1 runner.

package sqlcgensqlite

import "context"

const normalizePrimaryVaultIdentity = `-- name: NormalizePrimaryVaultIdentity :exec
UPDATE character_vaults SET config_version=?1
WHERE character_id=?2
`

type NormalizePrimaryVaultIdentityParams struct {
	ConfigVersion string
	CharacterID   int64
}

func (q *Queries) NormalizePrimaryVaultIdentity(ctx context.Context, arg NormalizePrimaryVaultIdentityParams) error {
	_, err := q.db.ExecContext(ctx, normalizePrimaryVaultIdentity, arg.ConfigVersion, arg.CharacterID)
	return err
}

const normalizeSecondaryVaultIdentity = `-- name: NormalizeSecondaryVaultIdentity :exec
UPDATE character_secondary_vaults SET config_version=?1
WHERE character_id=?2
`

type NormalizeSecondaryVaultIdentityParams struct {
	ConfigVersion string
	CharacterID   int64
}

func (q *Queries) NormalizeSecondaryVaultIdentity(ctx context.Context, arg NormalizeSecondaryVaultIdentityParams) error {
	_, err := q.db.ExecContext(ctx, normalizeSecondaryVaultIdentity, arg.ConfigVersion, arg.CharacterID)
	return err
}
