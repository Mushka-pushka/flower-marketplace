package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	pgUniqueViolation = "23505"
	pgUndefinedTable  = "42P01"
)

// execer is implemented by both *pgxpool.Pool and pgx.Tx.
type execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// rowScanner is implemented by pgx.Row and pgx.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}

// execExpectingRow runs a write query and returns notFound when no row was affected.
func execExpectingRow(ctx context.Context, db execer, notFound error, query string, args ...any) error {
	tag, err := db.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return notFound
	}
	return nil
}

// pgErrorCode returns the PostgreSQL error code or an empty string.
func pgErrorCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func isUndefinedTable(err error) bool {
	return pgErrorCode(err) == pgUndefinedTable
}

// whereBuilder builds a WHERE clause with numbered placeholders.
type whereBuilder struct {
	conds []string
	args  []any
}

// add appends a condition. The format must contain a %d (or %[1]d) verb for the placeholder number.
func (b *whereBuilder) add(format string, value any) {
	b.args = append(b.args, value)
	b.conds = append(b.conds, fmt.Sprintf(format, len(b.args)))
}

func (b *whereBuilder) sql() string {
	if len(b.conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(b.conds, " AND ")
}

// pagination returns the LIMIT/OFFSET clause and the full argument list.
func (b *whereBuilder) pagination(limit, offset int) (string, []any) {
	n := len(b.args)
	args := append(append([]any{}, b.args...), limit, offset)
	return fmt.Sprintf(" LIMIT $%d OFFSET $%d", n+1, n+2), args
}

// escapeLike escapes LIKE wildcards in user input.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
