package user

import (
	"context"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"go.ripls.org/ripls/server/auth"
	api "go.ripls.org/ripls/server/gen/ripls/api"
	"go.ripls.org/ripls/server/gen/ripls/models"
	"go.ripls.org/ripls/server/storage"
)

// testTokenConfig signs the proof tokens these tests present.
var testTokenConfig = &auth.TokenConfig{
	Secret:     []byte("user-service-test-secret-at-least-32-bytes"),
	Expiration: time.Hour,
}

// emailProof returns a proof token for email, as VerifyEmailCode would.
func emailProof(t *testing.T, email string) string {
	t.Helper()
	token, _, err := testTokenConfig.GenerateEmailProofToken(email)
	if err != nil {
		t.Fatalf("mint proof token: %v", err)
	}
	return token
}

// insertPhoneOnlyUser inserts an account that signed up by phone: no email.
func insertPhoneOnlyUser(t *testing.T, s *storage.ProtoSQLStorage, phone string) (string, context.Context) {
	t.Helper()
	id := insertUserWithPhone(t, context.Background(), s, "", phone, models.AuthMethod_AUTH_METHOD_PHONE)
	return id, createAuthenticatedContext(id, "", models.Role_ROLE_USER)
}

func addEmail(ctx context.Context, service *Service, proof string) (*connect.Response[api.AddEmailAddressResponse], error) {
	return service.AddEmailAddress(ctx, connect.NewRequest(&api.AddEmailAddressRequest{EmailProofToken: proof}))
}

func storedUser(t *testing.T, um *auth.UserManager, id string) *models.User {
	t.Helper()
	u, err := um.GetUserByID(context.Background(), id)
	if err != nil {
		t.Fatalf("reload user: %v", err)
	}
	return u
}

func TestService_AddEmailAddress(t *testing.T) {
	const phone, email = "+15551234567", "pat@example.com"

	t.Run("attaches a verified email and keeps the phone and auth_method", func(t *testing.T) {
		service, userManager, sqlStorage := setupTestService(t)
		id, ctx := insertPhoneOnlyUser(t, sqlStorage, phone)

		resp, err := addEmail(ctx, service, emailProof(t, " Pat@Example.com "))
		if err != nil {
			t.Fatalf("AddEmailAddress: %v", err)
		}
		if resp.Msg.Email != email {
			t.Errorf("response email = %q, want %q", resp.Msg.Email, email)
		}

		got := storedUser(t, userManager, id)
		if got.Email != email {
			t.Errorf("stored email = %q, want %q", got.Email, email)
		}
		// EmailLogin accepts an account by this stamp, so it is what makes the
		// address a way to sign in.
		if got.EmailVerifiedAtUnixSec == nil {
			t.Error("email_verified_at_unix_sec is not set")
		}
		if got.GetPhoneNumber() != phone {
			t.Errorf("phone = %q, want %q", got.GetPhoneNumber(), phone)
		}
		if got.AuthMethod != models.AuthMethod_AUTH_METHOD_PHONE {
			t.Errorf("auth_method = %v, want PHONE", got.AuthMethod)
		}

		// The address must come back on the owner's profile read.
		profile, err := service.GetUser(ctx, connect.NewRequest(&api.GetUserRequest{UserId: id}))
		if err != nil {
			t.Fatalf("GetUser: %v", err)
		}
		if profile.Msg.Email != email {
			t.Errorf("GetUser email = %q, want %q", profile.Msg.Email, email)
		}
	})

	t.Run("adding the same address again changes nothing", func(t *testing.T) {
		service, userManager, sqlStorage := setupTestService(t)
		id, ctx := insertPhoneOnlyUser(t, sqlStorage, phone)

		if _, err := addEmail(ctx, service, emailProof(t, email)); err != nil {
			t.Fatalf("first AddEmailAddress: %v", err)
		}
		first := storedUser(t, userManager, id)
		if _, err := addEmail(ctx, service, emailProof(t, email)); err != nil {
			t.Fatalf("second AddEmailAddress: %v", err)
		}
		second := storedUser(t, userManager, id)
		if second.GetEmailVerifiedAtUnixSec() != first.GetEmailVerifiedAtUnixSec() || second.UpdatedAt != first.UpdatedAt {
			t.Error("a repeat call rewrote the account")
		}
	})

	t.Run("verifies an address the account already had unverified", func(t *testing.T) {
		service, userManager, _ := setupTestService(t)
		u, err := userManager.CreateUser(context.Background(), email, "Pat", models.Role_ROLE_USER)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}
		if _, err := addEmail(createAuthenticatedContext(u.Id, email, u.Role), service, emailProof(t, email)); err != nil {
			t.Fatalf("AddEmailAddress: %v", err)
		}
		if storedUser(t, userManager, u.Id).EmailVerifiedAtUnixSec == nil {
			t.Error("email_verified_at_unix_sec is not set")
		}
	})

	t.Run("rejects an address on another account", func(t *testing.T) {
		service, userManager, sqlStorage := setupTestService(t)
		if _, err := userManager.CreateUser(context.Background(), email, "Owner", models.Role_ROLE_USER); err != nil {
			t.Fatalf("create owner: %v", err)
		}
		id, ctx := insertPhoneOnlyUser(t, sqlStorage, phone)

		_, err := addEmail(ctx, service, emailProof(t, email))
		if connect.CodeOf(err) != connect.CodeAlreadyExists {
			t.Errorf("code = %v, want AlreadyExists", connect.CodeOf(err))
		}
		if got := storedUser(t, userManager, id).Email; got != "" {
			t.Errorf("stored email = %q, want empty", got)
		}
	})

	t.Run("rejects a second, different address", func(t *testing.T) {
		service, userManager, _ := setupTestService(t)
		u, err := userManager.CreateUser(context.Background(), "old@example.com", "Pat", models.Role_ROLE_USER)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}
		_, err = addEmail(createAuthenticatedContext(u.Id, u.Email, u.Role), service, emailProof(t, email))
		if connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Errorf("code = %v, want FailedPrecondition", connect.CodeOf(err))
		}
		if got := storedUser(t, userManager, u.Id).Email; got != "old@example.com" {
			t.Errorf("stored email = %q, want it unchanged", got)
		}
	})

	t.Run("rejects missing and unusable proofs", func(t *testing.T) {
		service, userManager, sqlStorage := setupTestService(t)
		id, ctx := insertPhoneOnlyUser(t, sqlStorage, phone)

		// A session token is signed with the same secret and can carry an
		// email, but it doesn't prove anyone reads mail there.
		session, err := testTokenConfig.GenerateToken(id, email, models.Role_ROLE_USER)
		if err != nil {
			t.Fatalf("mint session token: %v", err)
		}
		foreign, _, err := (&auth.TokenConfig{
			Secret: []byte("a-different-secret-that-is-32-bytes-long"), Expiration: time.Hour,
		}).GenerateEmailProofToken(email)
		if err != nil {
			t.Fatalf("mint foreign token: %v", err)
		}

		for name, tc := range map[string]struct {
			proof string
			want  connect.Code
		}{
			"missing":       {"", connect.CodeInvalidArgument},
			"garbage":       {"not-a-token", connect.CodeUnauthenticated},
			"session token": {session, connect.CodeUnauthenticated},
			"other secret":  {foreign, connect.CodeUnauthenticated},
		} {
			if _, err := addEmail(ctx, service, tc.proof); connect.CodeOf(err) != tc.want {
				t.Errorf("%s: code = %v, want %v", name, connect.CodeOf(err), tc.want)
			}
		}
		if got := storedUser(t, userManager, id).Email; got != "" {
			t.Errorf("stored email = %q, want empty", got)
		}
	})

	t.Run("rejects an unauthenticated caller", func(t *testing.T) {
		service, _, _ := setupTestService(t)
		_, err := addEmail(context.Background(), service, emailProof(t, email))
		if connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Errorf("code = %v, want Unauthenticated", connect.CodeOf(err))
		}
	})

	t.Run("two accounts racing for one address: one gets it", func(t *testing.T) {
		service, userManager, sqlStorage := setupTestService(t)
		_, ctxA := insertPhoneOnlyUser(t, sqlStorage, "+15550000001")
		_, ctxB := insertPhoneOnlyUser(t, sqlStorage, "+15550000002")
		proof := emailProof(t, email)

		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i, ctx := range []context.Context{ctxA, ctxB} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = addEmail(ctx, service, proof)
			}()
		}
		wg.Wait()

		won := 0
		for _, err := range errs {
			switch {
			case err == nil:
				won++
			case connect.CodeOf(err) != connect.CodeAlreadyExists:
				t.Errorf("loser got %v, want AlreadyExists", err)
			}
		}
		if won != 1 {
			t.Errorf("%d accounts got the address, want 1", won)
		}
		// With two rows this lookup fails and nobody can sign in by email.
		if _, err := userManager.GetUserByEmail(context.Background(), email); err != nil {
			t.Errorf("GetUserByEmail: %v", err)
		}
	})

	t.Run("claims invitations sent to the address", func(t *testing.T) {
		service, userManager, sqlStorage := setupTestService(t)
		bg := context.Background()
		inviter, err := userManager.CreateUser(bg, "inviter@example.com", "Inviter", models.Role_ROLE_USER)
		if err != nil {
			t.Fatalf("create inviter: %v", err)
		}
		comm := insertTestCommunity(t, bg, sqlStorage, inviter.Id)
		prov := &models.ProvisionalUser{
			Id:              uuid.New().String(),
			CommunityId:     comm.Id,
			CreatedByUserId: inviter.Id,
			Name:            "Pat",
			Contact:         &models.ProvisionalUser_Email{Email: email},
		}
		if _, err := sqlStorage.Insert(bg, prov); err != nil {
			t.Fatalf("insert provisional: %v", err)
		}
		id, ctx := insertPhoneOnlyUser(t, sqlStorage, phone)

		if _, err := addEmail(ctx, service, emailProof(t, email)); err != nil {
			t.Fatalf("AddEmailAddress: %v", err)
		}

		isMember, err := auth.IsMemberOfCommunity(bg, sqlStorage, comm.Id, id)
		if err != nil {
			t.Fatalf("IsMemberOfCommunity: %v", err)
		}
		if !isMember {
			t.Error("caller did not join the community they were invited to")
		}
		claimed := &models.ProvisionalUser{}
		if err := sqlStorage.GetByID(bg, prov.Id, claimed); err != nil {
			t.Fatalf("get provisional: %v", err)
		}
		if claimed.GetClaimedByUserId() != id {
			t.Errorf("claimed_by = %q, want %q", claimed.GetClaimedByUserId(), id)
		}
	})
}
