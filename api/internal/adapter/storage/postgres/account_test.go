package postgres

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"

	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

func TestAccountUniqueViolation(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want error
	}{
		{
			name: "username unique index violation",
			err:  &pgconn.PgError{Code: "23505", ConstraintName: "idx_accounts_username_lower"},
			want: port.ErrUsernameTaken,
		},
		{
			name: "wrapped email unique index violation",
			err:  fmt.Errorf("exec: %w", &pgconn.PgError{Code: "23505", ConstraintName: "idx_accounts_email_lower"}),
			want: port.ErrEmailTaken,
		},
		{
			name: "other unique constraint returns nil",
			err:  &pgconn.PgError{Code: "23505", ConstraintName: "accounts_pkey"},
			want: nil,
		},
		{
			name: "non-23505 pg error returns nil",
			err:  &pgconn.PgError{Code: "23503", ConstraintName: "idx_accounts_username_lower"},
			want: nil,
		},
		{
			name: "non-pg error returns nil",
			err:  errors.New("boom"),
			want: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := accountUniqueViolation(tc.err)
			if tc.want == nil {
				assert.Nil(t, got)
			} else {
				assert.ErrorIs(t, got, tc.want)
			}
		})
	}
}
