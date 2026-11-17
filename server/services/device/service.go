package device

import (
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect"

	"go.ripls.org/ripls/server/auth"
	"go.ripls.org/ripls/server/connecterr"
	api "go.ripls.org/ripls/server/gen/ripls/api"
	"go.ripls.org/ripls/server/gen/ripls/api/apiconnect"
	"go.ripls.org/ripls/server/gen/ripls/models"
	"go.ripls.org/ripls/server/logging"
	"go.ripls.org/ripls/server/notifications"
	"go.ripls.org/ripls/server/storage"
)

// Service implements the DeviceService RPC interface.
type Service struct {
	storage             *storage.ProtoSQLStorage
	notificationService notifications.Service
}

// New creates a new device service.
func New(sqlStorage *storage.ProtoSQLStorage, notifService notifications.Service) *Service {
	return &Service{
		storage:             sqlStorage,
		notificationService: notifService,
	}
}

// RegisterDeviceToken registers a device token for push notifications.
func (s *Service) RegisterDeviceToken(
	ctx context.Context,
	req *connect.Request[api.RegisterDeviceTokenRequest],
) (*connect.Response[api.RegisterDeviceTokenResponse], error) {
	authInfo, err := auth.RequireAuth(ctx)
	if err != nil {
		return nil, err
	}

	logger := logging.LoggerWithContext(ctx).With(
		"user_id", authInfo.UserID,
		"user_email", logging.MaskEmail(authInfo.Email),
	)

	logger.InfoContext(ctx, "registering device token",
		"platform", req.Msg.Platform,
		"device_token", logging.MaskToken(req.Msg.DeviceToken),
		"has_installation_id", req.Msg.InstallationId != "",
	)

	target := notifications.Target{
		DeviceToken:    req.Msg.DeviceToken,
		InstallationID: req.Msg.InstallationId,
	}
	if target.DeviceToken == "" && target.InstallationID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("installation_id or device_token is required"))
	}

	// Check if this app instance is already registered. A current client
	// identifies itself by installation ID alone; an older one sends a token,
	// with or without an installation ID. LookupDevice matches on either, so
	// an app instance that upgrades finds the row its older version made.
	existing, err := notifications.LookupDevice(ctx, s.storage, target)
	if err != nil {
		logger.ErrorContext(ctx, "failed to look up device",
			"error", err,
		)
		return nil, connecterr.Internal(ctx, "RegisterDeviceToken", err)
	}
	if existing != nil && existing.UserId == authInfo.UserID {
		// Already registered, return existing ID (idempotent).
		//
		// Except for whichever identifier the row lacks or has out of date. A
		// device registered before the client started reporting an
		// installation ID keeps re-registering the same token, so this early
		// return is the only place that row is ever seen again; without the
		// update it would stay on the deprecated token path forever (#3043).
		// An empty field in the request never clears a stored one: the token
		// stays as the fallback address for a row that has it.
		changed := false
		if target.InstallationID != "" && existing.InstallationId != target.InstallationID {
			existing.InstallationId = target.InstallationID
			changed = true
		}
		if target.DeviceToken != "" && existing.DeviceToken != target.DeviceToken {
			existing.DeviceToken = target.DeviceToken
			changed = true
		}
		if changed {
			if updErr := s.storage.Update(ctx, existing); updErr != nil {
				// Non-fatal: the stored identifiers still deliver.
				logger.WarnContext(ctx, "failed to update device identifiers",
					"device_id", existing.Id,
					"error", updErr,
				)
			}
		}
		logger.InfoContext(ctx, "device already registered",
			"device_id", existing.Id,
		)
		return connect.NewResponse(&api.RegisterDeviceTokenResponse{
			DeviceId: existing.Id,
		}), nil
	}

	// If the registration belongs to a different user, remove it (user
	// switched accounts)
	if existing != nil {
		logger.InfoContext(ctx, "device belongs to different user, removing old registration",
			"previous_user_id", existing.UserId,
		)
		if delErr := s.storage.Delete(ctx, existing); delErr != nil {
			logger.ErrorContext(ctx, "failed to delete old device registration",
				"error", delErr,
			)
		}
	}

	// Create new device registration
	now := time.Now().Unix()
	device := &models.UserDevice{
		UserId:           authInfo.UserID,
		DeviceToken:      req.Msg.DeviceToken,
		InstallationId:   req.Msg.InstallationId,
		Platform:         convertPlatform(req.Msg.Platform),
		CreatedAtUnixSec: now,
		LastUsedUnixSec:  now,
	}

	id, err := s.storage.Insert(ctx, device)
	if err != nil {
		logger.ErrorContext(ctx, "failed to insert device",
			"error", err,
		)
		return nil, connecterr.Internal(ctx, "RegisterDeviceToken", err)
	}

	logger.InfoContext(ctx, "registered device",
		"device_id", id,
	)

	return connect.NewResponse(&api.RegisterDeviceTokenResponse{
		DeviceId: id,
	}), nil
}

// UnregisterDeviceToken unregisters a device token.
func (s *Service) UnregisterDeviceToken(
	ctx context.Context,
	req *connect.Request[api.UnregisterDeviceTokenRequest],
) (*connect.Response[api.UnregisterDeviceTokenResponse], error) {
	authInfo, err := auth.RequireAuth(ctx)
	if err != nil {
		return nil, err
	}

	logger := logging.LoggerWithContext(ctx).With(
		"user_id", authInfo.UserID,
		"user_email", logging.MaskEmail(authInfo.Email),
	)

	logger.InfoContext(ctx, "unregistering device",
		"device_token", logging.MaskToken(req.Msg.DeviceToken),
		"has_installation_id", req.Msg.InstallationId != "",
	)

	target := notifications.Target{
		DeviceToken:    req.Msg.DeviceToken,
		InstallationID: req.Msg.InstallationId,
	}
	if target.DeviceToken == "" && target.InstallationID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("installation_id or device_token is required"))
	}

	// Use shared unregister logic from notification service
	if err := s.notificationService.UnregisterDevice(ctx, target); err != nil {
		logger.ErrorContext(ctx, "failed to unregister device",
			"error", err,
		)
		return nil, connecterr.Internal(ctx, "UnregisterDeviceToken", err)
	}

	return connect.NewResponse(&api.UnregisterDeviceTokenResponse{}), nil
}

// convertPlatform converts API platform enum to models platform enum.
func convertPlatform(apiPlatform api.DevicePlatform) models.DevicePlatform {
	switch apiPlatform {
	case api.DevicePlatform_DEVICE_PLATFORM_IOS:
		return models.DevicePlatform_DEVICE_PLATFORM_IOS
	case api.DevicePlatform_DEVICE_PLATFORM_ANDROID:
		return models.DevicePlatform_DEVICE_PLATFORM_ANDROID
	case api.DevicePlatform_DEVICE_PLATFORM_WEB:
		return models.DevicePlatform_DEVICE_PLATFORM_WEB
	default:
		return models.DevicePlatform_DEVICE_PLATFORM_UNSPECIFIED
	}
}

// Verify that Service implements the DeviceServiceHandler interface.
var _ apiconnect.DeviceServiceHandler = (*Service)(nil)
