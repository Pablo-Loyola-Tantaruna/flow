package sqlite

import (
	"context"
	"database/sql"
)

// querier is the read side shared by the database and a transaction.
type querier interface {
	queryContext
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
