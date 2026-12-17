package storage

import (
	"errors"
	"testing"

	"go.ripls.org/ripls/server/gen/ripls/models"
)

// TestUserEmailIndex covers which accounts may share an address: none that are
// live, except the ones that have no address at all.
func TestUserEmailIndex(t *testing.T) {
	ctx := t.Context()
	store, cleanup := SetupTestStorage(t)
	t.Cleanup(cleanup)

	insert := func(id, email string, deleted bool) error {
		u := &models.User{Id: id, Email: email, Name: id}
		if deleted {
			u.Deleted = &models.DeletedMetadata{DeletedByUserId: id, DeletedAtUnixSec: 1}
		}
		_, err := store.Insert(ctx, u)
		return err
	}

	for _, u := range []struct {
		id, email string
		deleted   bool
	}{
		{"no-email-1", "", false},
		{"no-email-2", "", false},
		{"gone", "pat@example.com", true},
		{"live", "pat@example.com", false},
	} {
		if err := insert(u.id, u.email, u.deleted); err != nil {
			t.Fatalf("insert %s: %v", u.id, err)
		}
	}

	err := insert("second", "pat@example.com", false)
	if !IsUniqueViolation(err, UserEmailIndex) {
		t.Errorf("second live account with the address: err = %v, want a violation of %s", err, UserEmailIndex)
	}
	if IsUniqueViolation(err, "some_other_index") {
		t.Error("IsUniqueViolation matched an index that did not reject the write")
	}
	if IsUniqueViolation(nil, UserEmailIndex) || IsUniqueViolation(errors.New("boom"), UserEmailIndex) {
		t.Error("IsUniqueViolation matched an unrelated error")
	}
}
