package database

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsUniqueViolation(t *testing.T) {
	unique := &pgconn.PgError{Code: "23505", ConstraintName: "purchases_buyer_idempotency_unique"}
	tests := []struct {
		name        string
		err         error
		constraints []string
		want        bool
	}{
		{"nil", nil, nil, false},
		{"plain error", errors.New("boom"), nil, false},
		{"other code", &pgconn.PgError{Code: "23503"}, nil, false},
		{"any constraint", unique, nil, true},
		{"wrapped", fmt.Errorf("insert: %w", unique), nil, true},
		{"matching constraint", unique, []string{"purchases_buyer_idempotency_unique"}, true},
		{"other constraint", unique, []string{"reviews_purchase_item_unique"}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsUniqueViolation(test.err, test.constraints...); got != test.want {
				t.Fatalf("IsUniqueViolation() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestNewIDIsUUIDv7(t *testing.T) {
	id, err := NewID()
	if err != nil || len(id) != 36 || id[14] != '7' {
		t.Fatalf("NewID() = %q, %v", id, err)
	}
}
