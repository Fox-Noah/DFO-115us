-- Identity is metadata for the validated current vault shape. Updating it
-- never changes stored slots, items or timestamps.
-- name: NormalizePrimaryVaultIdentity :exec
UPDATE character_vaults SET config_version=sqlc.arg(config_version)
WHERE character_id=sqlc.arg(character_id);

-- name: NormalizeSecondaryVaultIdentity :exec
UPDATE character_secondary_vaults SET config_version=sqlc.arg(config_version)
WHERE character_id=sqlc.arg(character_id);
