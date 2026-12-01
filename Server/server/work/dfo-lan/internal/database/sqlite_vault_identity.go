package database

import (
	"context"
	"dfolan/internal/database/sqlcgen"
	"dfolan/internal/database/sqlcgensqlite"
)

func (q *sqliteQueries) NormalizePrimaryVaultIdentity(ctx context.Context, arg sqlcgen.NormalizePrimaryVaultIdentityParams) error {
	return q.Queries.NormalizePrimaryVaultIdentity(ctx, sqlcgensqlite.NormalizePrimaryVaultIdentityParams(arg))
}

func (q *sqliteQueries) NormalizeSecondaryVaultIdentity(ctx context.Context, arg sqlcgen.NormalizeSecondaryVaultIdentityParams) error {
	return q.Queries.NormalizeSecondaryVaultIdentity(ctx, sqlcgensqlite.NormalizeSecondaryVaultIdentityParams(arg))
}
