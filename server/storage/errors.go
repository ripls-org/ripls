package storage

import (
	"errors"

	"github.com/lib/pq"
)

// UserEmailIndex is the unique index that keeps one address on one live
// account. Pass it to IsUniqueViolation to recognize a write it rejected.
const UserEmailIndex = "idx_user_email_unique"

// uniqueViolation is the SQLSTATE PostgreSQL reports when a write breaks a
// unique index or constraint.
const uniqueViolation = "23505"

// IsUniqueViolation reports whether err is a write that the named unique index
// rejected. It names the index because a row can break more than one, and each
// means something different to the caller.
func IsUniqueViolation(err error, index string) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && string(pqErr.Code) == uniqueViolation && pqErr.Constraint == index
}

// ErrRecordNotFound is returned when a Get/Update target is missing.
var ErrRecordNotFound = errors.New("storage: record not found")

// ErrMediaDeletedDuringCopy is returned by CopyStockImageForUser when the new
// media record was deleted while its bucket copy ran, typically because its
// owner or community was deleted meanwhile. The copied object has been removed;
// there is nothing to retry, so callers treat it as an outcome, not a failure.
var ErrMediaDeletedDuringCopy = errors.New("storage: media deleted during copy")

// ErrForUpdateOutsideTransaction is returned when GetByID is called with
// QueryOptions{ForUpdate: true} outside of a WithTx callback. SELECT FOR UPDATE
// outside a transaction acquires and immediately releases a lock, which is
// not useful and almost certainly a caller bug.
var ErrForUpdateOutsideTransaction = errors.New("storage: ForUpdate requires an active transaction")
