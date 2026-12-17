package storage

import (
	"context"
	"testing"
)

// smsOptOutTableExists reports whether the sms_opt_out table is present.
func smsOptOutTableExists(t *testing.T, store *ProtoSQLStorage) bool {
	t.Helper()
	var exists bool
	if err := store.db.QueryRowContext(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM pg_tables WHERE tablename = 'sms_opt_out')`,
	).Scan(&exists); err != nil {
		t.Fatalf("query pg_tables: %v", err)
	}
	return exists
}

func TestDropSMSOptOutData_DropsTableAndColumn(t *testing.T) {
	store, cleanup := SetupTestStorage(t)
	defer cleanup()
	ctx := context.Background()

	// Recreate what a server that still had the channel would have left.
	for _, stmt := range []string{
		`CREATE TABLE sms_opt_out (id TEXT PRIMARY KEY, phone_number TEXT)`,
		`INSERT INTO sms_opt_out (id, phone_number) VALUES ('1', '+15551234567')`,
		`ALTER TABLE "user" ADD COLUMN sms_optout_disclosed_at_unix_sec BIGINT`,
	} {
		if _, err := store.db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}

	if err := store.DropSMSOptOutData(ctx); err != nil {
		t.Fatalf("DropSMSOptOutData: %v", err)
	}

	if smsOptOutTableExists(t, store) {
		t.Error("sms_opt_out table should be gone")
	}
	exists, err := store.columnExists(ctx, "user", "sms_optout_disclosed_at_unix_sec")
	if err != nil {
		t.Fatalf("columnExists: %v", err)
	}
	if exists {
		t.Error("user.sms_optout_disclosed_at_unix_sec should be gone")
	}
}

func TestDropSMSOptOutData_NoopWhenAbsent(t *testing.T) {
	store, cleanup := SetupTestStorage(t)
	defer cleanup()
	ctx := context.Background()

	if smsOptOutTableExists(t, store) {
		t.Fatal("a fresh database should not create sms_opt_out")
	}
	for i := range 2 {
		if err := store.DropSMSOptOutData(ctx); err != nil {
			t.Fatalf("call %d on absent data: %v", i+1, err)
		}
	}
}
