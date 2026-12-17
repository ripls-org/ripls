package storage

import (
	"context"
	"fmt"

	"go.ripls.org/ripls/server/logging"
)

// DropSMSOptOutData idempotently drops what the removed text-message channel
// (#113) left in the database: the sms_opt_out table, which held one phone
// number per row, and the user.sms_optout_disclosed_at_unix_sec column, a flat
// copy of the now-reserved proto field 22.
//
// It ships in the same release that removes the sending code. A server rolled
// back to the previous image recreates both empty, so PLATFORM_SMS_ENABLED must
// be gone from the host's config before this image first starts; otherwise the
// old server could text numbers that had opted out.
//
// Idempotent: later runs find neither and change nothing.
func (s *ProtoSQLStorage) DropSMSOptOutData(ctx context.Context) error {
	logger := logging.LoggerWithContext(ctx).With("operation", "DropSMSOptOutData")

	if _, err := s.db.ExecContext(ctx, `DROP TABLE IF EXISTS sms_opt_out`); err != nil {
		return fmt.Errorf("drop sms_opt_out: %w", err)
	}

	exists, err := s.columnExists(ctx, "user", "sms_optout_disclosed_at_unix_sec")
	if err != nil {
		return fmt.Errorf("check user.sms_optout_disclosed_at_unix_sec existence: %w", err)
	}
	if !exists {
		logger.DebugContext(ctx, "sms opt-out data already dropped")
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE "user" DROP COLUMN IF EXISTS sms_optout_disclosed_at_unix_sec`); err != nil {
		return fmt.Errorf("drop user.sms_optout_disclosed_at_unix_sec: %w", err)
	}
	logger.InfoContext(ctx, "sms opt-out data dropped")
	return nil
}
