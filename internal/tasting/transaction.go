package tasting

import (
	"context"
	"database/sql"
)

// The generated queries and the database, so the service can run a transaction.
type Repository struct {
	*Queries
	db	*sql.DB
}

var _ repository = (*Repository)(nil)

func NewRepository(db *sql.DB) *Repository {
	return &Repository{Queries: New(db), db: db}
}

// Runs fn in one transaction. If fn returns an error, nothing is saved.
func (r *Repository) InTx(ctx context.Context, fn func(repo Querier) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := fn(r.WithTx(tx)); err != nil {
		return err
	}

	return tx.Commit()
}
