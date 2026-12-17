package user

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	"go.ripls.org/ripls/server/auth"
	"go.ripls.org/ripls/server/clock"
	"go.ripls.org/ripls/server/connecterr"
	api "go.ripls.org/ripls/server/gen/ripls/api"
	"go.ripls.org/ripls/server/gen/ripls/models"
	"go.ripls.org/ripls/server/logging"
	"go.ripls.org/ripls/server/provisional"
	"go.ripls.org/ripls/server/storage"
)

// errDifferentEmail aborts the write when the account already has another
// address. Changing an address is a different operation, with its own risks.
var errDifferentEmail = errors.New("account already has a different email")

// AddEmailAddress attaches a verified email address to the calling account as
// an additional sign-in method (#113). It is the inverse of AddPhoneNumber: a
// person who signed up by phone gains a second way in, and a way to be reached
// without the app.
//
// The address comes from the proof token that LoginService.VerifyEmailCode
// mints, never from the request, so the two can't disagree. auth_method is left
// alone: it records how the account was created.
//
// Invitations sent to the address, in any community, are claimed as they are at
// registration.
func (s *Service) AddEmailAddress(
	ctx context.Context,
	req *connect.Request[api.AddEmailAddressRequest],
) (*connect.Response[api.AddEmailAddressResponse], error) {
	// Caller-only: the request carries no user_id, so there is no way to add an
	// address to another account.
	authInfo, err := auth.RequireAuth(ctx)
	if err != nil {
		return nil, err
	}

	if req.Msg.EmailProofToken == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("email_proof_token is required"))
	}

	logger := logging.LoggerWithContext(ctx).With(
		"operation", "AddEmailAddress",
		"user_id", authInfo.UserID,
		"remote_addr", logging.RemoteAddrFromContext(ctx),
	)

	proven, err := s.authTokenConfig.ValidateEmailProofToken(req.Msg.EmailProofToken)
	if err != nil {
		logger.WarnContext(ctx, "add_email_rejected", "reason", "email_proof_invalid")
		// Not Unauthenticated: the session is fine, and clients sign the person
		// out on that code.
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("email verification failed — request a new code"))
	}
	email := auth.NormalizeEmail(proven)
	logger = logger.With("user_email", logging.MaskEmail(email))

	// The caller proved they receive mail here, so saying the address is taken
	// tells them nothing they couldn't learn by signing in with it. Merging two
	// accounts is out of scope (#2602).
	existing, err := s.userManager.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, connecterr.Internal(ctx, "AddEmailAddress", err, "detail", "failed to check existing email")
	}
	if existing != nil && existing.Id != authInfo.UserID {
		logger.WarnContext(ctx, "add_email_rejected", "reason", "other_account", "existing_user_id", existing.Id)
		return nil, errEmailTaken()
	}

	user, added, err := s.attachEmail(ctx, authInfo.UserID, email)
	switch {
	case errors.Is(err, errDifferentEmail):
		logger.WarnContext(ctx, "add_email_rejected", "reason", "different_email_set")
		return nil, connect.NewError(connect.CodeFailedPrecondition,
			fmt.Errorf("this account already has a different email address"))
	case storage.IsUniqueViolation(err, storage.UserEmailIndex):
		// Another account took the address after the check above.
		logger.WarnContext(ctx, "add_email_rejected", "reason", "other_account_race")
		return nil, errEmailTaken()
	case err != nil:
		return nil, connecterr.Internal(ctx, "AddEmailAddress", err, "detail", "failed to attach email")
	}
	if added {
		logger.InfoContext(ctx, "email_added")
	}

	provisional.PromoteByEmail(ctx, s.storage, s.bus, user)

	return connect.NewResponse(&api.AddEmailAddressResponse{Email: email}), nil
}

func errEmailTaken() error {
	return connect.NewError(connect.CodeAlreadyExists,
		fmt.Errorf("this email address is already linked to another account"))
}

// attachEmail sets a proven address on the account and returns the account as
// stored. It reloads the row under a lock, so a profile save happening at the
// same time is not overwritten. added is false when the account already had the
// address, verified.
func (s *Service) attachEmail(ctx context.Context, userID, email string) (user *models.User, added bool, err error) {
	err = s.storage.WithTx(ctx, nil, func(tx *storage.ProtoSQLStorage) error {
		user = &models.User{}
		if err := tx.GetByID(ctx, userID, user, storage.QueryOptions{ForUpdate: true}); err != nil {
			return fmt.Errorf("failed to load user: %w", err)
		}

		current := auth.NormalizeEmail(user.Email)
		if current != "" && current != email {
			return errDifferentEmail
		}
		if current == email && user.EmailVerifiedAtUnixSec != nil {
			return nil
		}

		now := clock.UnixSec(ctx)
		user.Email = email
		user.EmailVerifiedAtUnixSec = &now
		user.UpdatedAt = now
		added = true
		return tx.Update(ctx, user)
	})
	return user, added, err
}
