package integration_tests

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"go.ripls.org/ripls/server/email"
	"go.ripls.org/ripls/server/gen/ripls/models"
	"go.ripls.org/ripls/server/notifications"
	"go.ripls.org/ripls/server/notifications/noop"
	"go.ripls.org/ripls/server/storage"
)

// off_app_fallback_test.go is the integration proof for the off-app
// notification channel (#2492): when a recipient has no active app device,
// NotifyUser must reach them by email, and the message must carry a *resolvable*
// `/go/{code}` short link pointing at the notification's entity. It exercises
// the real path end to end: NotifyUser → device lookup (real DB, no devices) →
// dispatchOffApp → the real community ShortLinkCodeForEntity resolver (real
// community service + DB) → the email sender.
//
// It drives NotifyUser directly rather than through the community event bus.
// Who gets notified for a given event (the subscriber's recipient resolution)
// is covered by the community_subscriber tests; this test owns the off-app
// *delivery*.

const (
	offAppInviteePhone = "+14155557654"
	offAppInviteeEmail = "invitee-offapp@example.com"
)

// offAppHarness is a fully-wired off-app notification stack over a fresh test
// DB: the real notification service (with a mock email sender and the real
// community share-link resolver), plus a seeded host, a deviceless invitee
// (phone + email on file), a community the invitee belongs to, and an
// experience shared into it. The notification under test references that
// experience so the deep link has a real target to resolve.
type offAppHarness struct {
	db           *storage.ProtoSQLStorage
	notif        notifications.Service
	mockEmail    *email.MockEmailService
	inviteeID    string
	communityID  string
	experienceID string
	notification *models.Notification
}

func newOffAppHarness(t *testing.T) *offAppHarness {
	t.Helper()
	db, cleanup := storage.SetupTestStorage(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	bucket, err := storage.NewLocalBucketStorage(t.TempDir(), "http://localhost:8080")
	if err != nil {
		t.Fatalf("bucket: %v", err)
	}

	mockEmail := &email.MockEmailService{}

	// The community service (which owns the resolver) needs the notification
	// service, and the notification service needs the resolver — the same
	// late-binding main.go uses. Resolve through a closure assigned once the
	// community service exists.
	var resolve notifications.ShareLinkResolver
	notif := notifications.NewService(
		[]notifications.Provider{noop.NewProvider(models.DevicePlatform_DEVICE_PLATFORM_IOS)},
		db,
		notifications.WithOffAppEmail(notifications.OffAppEmailConfig{
			Enabled:     true,
			Sender:      mockEmail,
			AppBaseURL:  "https://test.example.com",
			UnsubSecret: []byte("test-unsub-secret"),
		}),
		notifications.WithShareLinkResolver(func(ctx context.Context, c, e, g, r string) (string, error) {
			return resolve(ctx, c, e, g, r)
		}),
	)
	communitySvc, _ := newTestCommunityService(t, db, bucket, notif)
	resolve = communitySvc.ShortLinkCodeForEntity

	hostID := uuid.New().String()
	inviteeID := uuid.New().String()
	insertUser(t, db, hostID, "host-offapp@example.com", "Host")

	// The invitee is deviceless (no UserDevice row) with both a phone and an
	// email on file: having a phone must not keep the email from being sent.
	phone := offAppInviteePhone
	if _, err := db.Insert(ctx, &models.User{
		Id:          inviteeID,
		Name:        "Deviceless Invitee",
		Email:       offAppInviteeEmail,
		PhoneNumber: &phone,
	}); err != nil {
		t.Fatalf("seed invitee: %v", err)
	}

	communityID := uuid.New().String()
	if _, err := db.Insert(ctx, &models.Community{
		Id: communityID, Name: "Block Party Crew", CreatorId: hostID, OwnerUserId: hostID,
	}); err != nil {
		t.Fatalf("seed community: %v", err)
	}
	if _, err := db.Insert(ctx, &models.CommunityUser{
		Id: uuid.New().String(), CommunityId: communityID, UserId: inviteeID, InviterId: hostID,
	}); err != nil {
		t.Fatalf("seed membership: %v", err)
	}

	experienceID := uuid.New().String()
	if _, err := db.Insert(ctx, &models.Experience{
		Id: experienceID, Name: "Block Party", OwnerId: hostID,
		State: models.ExperienceState_EXPERIENCE_STATE_ACTIVE,
	}); err != nil {
		t.Fatalf("seed experience: %v", err)
	}
	if _, err := db.Insert(ctx, &models.CommunityExperience{
		Id: uuid.New().String(), CommunityId: communityID, ExperienceId: experienceID,
	}); err != nil {
		t.Fatalf("seed community-experience: %v", err)
	}

	notification := &models.Notification{
		Title: "New event: Block Party",
		Body:  "Block Party was just added to Block Party Crew.",
		Payload: &models.Notification_CommunityEvent{
			CommunityEvent: &models.CommunityEventPayload{
				CommunityId:  communityID,
				ExperienceId: &experienceID,
				EventType:    "EXPERIENCE_CREATED",
			},
		},
	}

	return &offAppHarness{
		db: db, notif: notif, mockEmail: mockEmail,
		inviteeID: inviteeID, communityID: communityID,
		experienceID: experienceID, notification: notification,
	}
}

// shortLinkCodeIn extracts the `/go/{code}` short code from a link, or fails
// the test if none is present.
func shortLinkCodeIn(t *testing.T, link string) string {
	t.Helper()
	_, code, found := strings.Cut(link, "/go/")
	if !found || code == "" {
		t.Fatalf("expected a /go short link, got: %q", link)
	}
	return code
}

// assertResolvesToExperience looks the short code up in ShareLink storage and
// asserts it targets the expected experience — proving the link in the message
// is real and points at the right entity, not just well-formed.
func (h *offAppHarness) assertResolvesToExperience(t *testing.T, code string) {
	t.Helper()
	rows, err := h.db.QueryByField(context.Background(), "short_code", code, &models.ShareLink{})
	if err != nil {
		t.Fatalf("look up share link %q: %v", code, err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected exactly 1 share link for code %q, got %d", code, len(rows))
	}
	link := rows[0].(*models.ShareLink)
	if got := link.GetExperienceId(); got != h.experienceID {
		t.Errorf("share link targets experience %q, want %q", got, h.experienceID)
	}
	if link.CommunityId != h.communityID {
		t.Errorf("share link community %q, want %q", link.CommunityId, h.communityID)
	}
}

// TestOffAppFallback_DevicelessRecipientGetsEmailWithResolvableLink is the
// headline case: a deviceless recipient is emailed, and the email carries a /go
// link that resolves to the notification's experience.
func TestOffAppFallback_DevicelessRecipientGetsEmailWithResolvableLink(t *testing.T) {
	h := newOffAppHarness(t)

	if err := h.notif.NotifyUser(context.Background(), h.inviteeID, h.notification); err != nil {
		t.Fatalf("NotifyUser: %v", err)
	}

	if len(h.mockEmail.Notifications) != 1 {
		t.Fatalf("expected exactly 1 email, got %d", len(h.mockEmail.Notifications))
	}
	in := h.mockEmail.Notifications[0]
	if in.ToEmail != offAppInviteeEmail {
		t.Errorf("email to %q, want %q", in.ToEmail, offAppInviteeEmail)
	}
	h.assertResolvesToExperience(t, shortLinkCodeIn(t, in.ActionURL))
}

// TestOffAppFallback_DeviceUserGetsPushNotOffApp proves a recipient WITH an
// active device is pushed (handled by the provider), and no off-app message is
// sent — the off-app channel is strictly the no-device fallback.
func TestOffAppFallback_DeviceUserGetsPushNotOffApp(t *testing.T) {
	h := newOffAppHarness(t)
	if _, err := h.db.Insert(context.Background(), &models.UserDevice{
		Id: uuid.New().String(), UserId: h.inviteeID,
		DeviceToken: "tok-" + uuid.New().String(),
		Platform:    models.DevicePlatform_DEVICE_PLATFORM_IOS,
	}); err != nil {
		t.Fatalf("register device: %v", err)
	}

	if err := h.notif.NotifyUser(context.Background(), h.inviteeID, h.notification); err != nil {
		t.Fatalf("NotifyUser: %v", err)
	}

	if got := len(h.mockEmail.Notifications); got != 0 {
		t.Errorf("device user must not be emailed off-app, got %d emails", got)
	}
}
