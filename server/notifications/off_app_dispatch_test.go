package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"go.ripls.org/ripls/server/gen/ripls/models"
	"go.ripls.org/ripls/server/logging"
	"go.ripls.org/ripls/server/storage"
)

func insertDevicelessUser(t *testing.T, store *storage.ProtoSQLStorage, emailAddr, phone string) string {
	t.Helper()
	u := &models.User{
		Email: emailAddr,
		Name:  "Deviceless",
		Role:  models.Role_ROLE_USER,
	}
	if phone != "" {
		u.PhoneNumber = proto.String(phone)
	}
	id, err := store.Insert(context.Background(), u)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

func notify(t *testing.T, svc *service, ctx context.Context, userID string) {
	t.Helper()
	if err := svc.NotifyUser(ctx, userID, &models.Notification{Title: "Heads up", Body: "Something happened."}); err != nil {
		t.Fatalf("NotifyUser: %v", err)
	}
}

func TestDispatch_PhoneAndEmailRecipientIsEmailed(t *testing.T) {
	sender := &fakeEmailSender{}
	svc, store := setupOffAppService(t, sender)
	id := insertDevicelessUser(t, store, "both@example.com", "+14155551234")

	notify(t, svc, context.Background(), id)

	if len(sender.sent) != 1 {
		t.Errorf("expected 1 email, got %d", len(sender.sent))
	}
}

// A phone number alone is not a notification channel: the recipient is
// suppressed, and the log says why.
func TestDispatch_PhoneOnlyRecipientIsSuppressed(t *testing.T) {
	sender := &fakeEmailSender{}
	svc, store := setupOffAppService(t, sender)
	id := insertDevicelessUser(t, store, "", "+14155551234")

	var buf bytes.Buffer
	notify(t, svc, ctxWithLogBuffer(&buf), id)

	if len(sender.sent) != 0 {
		t.Errorf("expected no email without an address, got %d", len(sender.sent))
	}
	if got := countLogs(&buf, map[string]string{"outcome": "suppressed_no_handle"}); got != 1 {
		t.Errorf("expected one suppressed_no_handle log, got %d", got)
	}
}

// insertSimulationUser inserts a deviceless user tagged with a SimulationId —
// the marker the E2E suite and load-test harness set at registration. Such users
// must never reach a real (or mock) delivery provider (#2588).
func insertSimulationUser(t *testing.T, store *storage.ProtoSQLStorage, emailAddr string) string {
	t.Helper()
	id, err := store.Insert(context.Background(), &models.User{
		Email:        emailAddr,
		Name:         "Simulation",
		Role:         models.Role_ROLE_USER,
		SimulationId: proto.String("sim-test-123"),
	})
	if err != nil {
		t.Fatalf("insert simulation user: %v", err)
	}
	return id
}

// ctxWithLogBuffer returns a context whose logger writes JSON lines into
// buf, so tests can assert on the dispatch outcome log lines.
func ctxWithLogBuffer(buf *bytes.Buffer) context.Context {
	logger := logging.NewLogger(logging.Options{Format: "json", Output: buf})
	return logging.WithLogger(context.Background(), logger)
}

// countLogs counts the log entries whose fields match every pair in want. The
// outcome log line is the observable record of a suppression (it feeds log
// queries; there is no in-process counter).
func countLogs(buf *bytes.Buffer, want map[string]string) int {
	count := 0
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		matches := true
		for field, value := range want {
			if entry[field] != value {
				matches = false
				break
			}
		}
		if matches {
			count++
		}
	}
	return count
}

// simulationSuppressed matches the log line the simulation guard writes.
var simulationSuppressed = map[string]string{"outcome": "suppressed_simulation", "channel": "email"}

func TestDispatch_SimulationRecipientSuppressed(t *testing.T) {
	sender := &fakeEmailSender{}
	svc, store := setupOffAppService(t, sender)
	id := insertSimulationUser(t, store, "sim@e2etest.example.com")

	var buf bytes.Buffer
	notify(t, svc, ctxWithLogBuffer(&buf), id)

	if len(sender.sent) != 0 {
		t.Errorf("simulation recipient must not be emailed, got %d emails", len(sender.sent))
	}
	if got := countLogs(&buf, simulationSuppressed); got != 1 {
		t.Errorf("expected one suppressed_simulation log, got %d", got)
	}
}

func TestDispatch_NonSimulationRecipientNotSuppressed(t *testing.T) {
	// Regression: a real (untagged) deviceless recipient still gets email and does
	// not trip the simulation guard — the guard is specific to simulation users.
	sender := &fakeEmailSender{}
	svc, store := setupOffAppService(t, sender)
	id := insertDevicelessUser(t, store, "real@example.com", "")

	var buf bytes.Buffer
	notify(t, svc, ctxWithLogBuffer(&buf), id)

	if len(sender.sent) != 1 {
		t.Errorf("non-simulation recipient should be emailed, got %d", len(sender.sent))
	}
	if got := countLogs(&buf, simulationSuppressed); got != 0 {
		t.Errorf("non-simulation recipient must not log suppressed_simulation, got %d", got)
	}
}
