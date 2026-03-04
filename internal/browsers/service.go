package browsers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/brian-nunez/bbaas-api/internal/applications"
	"github.com/brian-nunez/bbaas-api/internal/authorization"
	"github.com/brian-nunez/bbaas-api/internal/data"
	"github.com/brian-nunez/bbaas-api/internal/security"
)

var (
	ErrBrowserNotFound   = errors.New("browser not found")
	ErrRecordingNotFound = errors.New("recording not found")
	ErrForbidden         = errors.New("forbidden")
)

type Service struct {
	client        ManagerClient
	store         *data.Store
	authorization *authorization.APIAuthorizer
	publicCDPBase string
	now           func() time.Time
}

func NewService(client ManagerClient, store *data.Store, authorizer *authorization.APIAuthorizer, publicCDPBase string) *Service {
	return &Service{
		client:        client,
		store:         store,
		authorization: authorizer,
		publicCDPBase: strings.TrimSpace(publicCDPBase),
		now:           time.Now,
	}
}

func (s *Service) SpawnForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal, request SpawnRequest) (SpawnResponse, error) {
	if !s.can(principal, "browsers.write") {
		return SpawnResponse{}, ErrForbidden
	}

	spawnedBrowser, err := s.client.Spawn(ctx, request)
	if err != nil {
		return SpawnResponse{}, err
	}

	recordID, err := security.GeneratePrefixedToken("bsn", 14)
	if err != nil {
		return SpawnResponse{}, fmt.Errorf("generate browser session id: %w", err)
	}

	record := data.BrowserSessionRecord{
		ID:                recordID,
		ApplicationID:     principal.ApplicationID,
		ExternalBrowserID: spawnedBrowser.Browser.ID,
		Status:            "RUNNING",
		CDPURL:            spawnedBrowser.Browser.CDPURL,
		CDPHTTPURL:        spawnedBrowser.Browser.CDPHTTPURL,
		Headless:          spawnedBrowser.Browser.Headless,
		SpawnTaskProcess:  strings.TrimSpace(spawnedBrowser.SpawnTaskProcessID),
		CreatedAt:         spawnedBrowser.Browser.CreatedAt,
		LastActiveAt:      spawnedBrowser.Browser.LastActiveAt,
		IdleTimeout:       spawnedBrowser.Browser.IdleTimeoutSeconds,
		ExpiresAt:         spawnedBrowser.Browser.ExpiresAt,
	}
	if spawnedBrowser.SpawnedByWorkerID != 0 {
		workerID := spawnedBrowser.SpawnedByWorkerID
		record.SpawnedByWorkerID = &workerID
	}

	if err := s.store.CreateBrowserSession(ctx, record); err != nil {
		return SpawnResponse{}, fmt.Errorf("persist browser session: %w", err)
	}

	spawnedBrowser.Browser = RewriteBrowserForPublicGateway(spawnedBrowser.Browser, s.publicCDPBase)
	return spawnedBrowser, nil
}

func (s *Service) ListForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal) ([]Browser, error) {
	if !s.can(principal, "browsers.read") {
		return nil, ErrForbidden
	}

	recordedSessions, err := s.store.ListBrowserSessionsByApplicationID(ctx, principal.ApplicationID)
	if err != nil {
		return nil, fmt.Errorf("list tracked browser sessions: %w", err)
	}

	activeFromUpstream, err := s.client.List(ctx)
	if err != nil {
		return nil, err
	}

	upstreamByID := make(map[string]Browser, len(activeFromUpstream))
	for _, browser := range activeFromUpstream {
		upstreamByID[browser.ID] = browser
	}

	ownedBrowsers := make([]Browser, 0)
	now := s.now().UTC()
	for _, session := range recordedSessions {
		if session.Status == "COMPLETED" {
			continue
		}

		upstreamBrowser, found := upstreamByID[session.ExternalBrowserID]
		if !found {
			_ = s.store.MarkBrowserSessionCompleted(ctx, principal.ApplicationID, session.ExternalBrowserID, now)
			continue
		}

		upstreamBrowser = RewriteBrowserForPublicGateway(upstreamBrowser, s.publicCDPBase)
		ownedBrowsers = append(ownedBrowsers, upstreamBrowser)
	}

	sort.Slice(ownedBrowsers, func(i int, j int) bool {
		return ownedBrowsers[i].CreatedAt.After(ownedBrowsers[j].CreatedAt)
	})

	return ownedBrowsers, nil
}

func (s *Service) GetForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal, browserID string) (Browser, error) {
	if !s.can(principal, "browsers.read") {
		return Browser{}, ErrForbidden
	}

	if _, err := s.getTrackedSession(ctx, principal.ApplicationID, browserID); err != nil {
		return Browser{}, err
	}

	browser, err := s.client.Get(ctx, browserID)
	if err != nil {
		if isNotFoundError(err) {
			_ = s.store.MarkBrowserSessionCompleted(ctx, principal.ApplicationID, browserID, s.now().UTC())
			return Browser{}, ErrBrowserNotFound
		}
		return Browser{}, err
	}

	if err := s.store.UpdateBrowserSessionHeartbeat(ctx, principal.ApplicationID, browser.ID, mapBrowserToSessionRecord(principal.ApplicationID, browser)); err != nil {
		return Browser{}, fmt.Errorf("update browser heartbeat: %w", err)
	}

	browser = RewriteBrowserForPublicGateway(browser, s.publicCDPBase)
	return browser, nil
}

func (s *Service) KeepAliveForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal, browserID string) (Browser, error) {
	if !s.can(principal, "browsers.write") {
		return Browser{}, ErrForbidden
	}

	if _, err := s.getTrackedSession(ctx, principal.ApplicationID, browserID); err != nil {
		return Browser{}, err
	}

	browser, err := s.client.KeepAlive(ctx, browserID)
	if err != nil {
		if isNotFoundError(err) {
			_ = s.store.MarkBrowserSessionCompleted(ctx, principal.ApplicationID, browserID, s.now().UTC())
			return Browser{}, ErrBrowserNotFound
		}
		return Browser{}, err
	}

	if err := s.store.UpdateBrowserSessionHeartbeat(ctx, principal.ApplicationID, browser.ID, mapBrowserToSessionRecord(principal.ApplicationID, browser)); err != nil {
		return Browser{}, fmt.Errorf("update browser heartbeat: %w", err)
	}

	browser = RewriteBrowserForPublicGateway(browser, s.publicCDPBase)
	return browser, nil
}

func (s *Service) CloseForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal, browserID string) error {
	if !s.can(principal, "browsers.delete") {
		return ErrForbidden
	}

	if _, err := s.getTrackedSession(ctx, principal.ApplicationID, browserID); err != nil {
		return err
	}

	if err := s.client.Close(ctx, browserID); err != nil {
		if isNotFoundError(err) {
			_ = s.store.MarkBrowserSessionCompleted(ctx, principal.ApplicationID, browserID, s.now().UTC())
			return ErrBrowserNotFound
		}
		return err
	}

	if err := s.store.MarkBrowserSessionCompleted(ctx, principal.ApplicationID, browserID, s.now().UTC()); err != nil {
		return fmt.Errorf("mark browser session completed: %w", err)
	}

	return nil
}

func (s *Service) StartRecordingForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal, browserID string, request StartRecordingRequest) (StartRecordingResponse, error) {
	if !s.can(principal, "browsers.write") {
		return StartRecordingResponse{}, ErrForbidden
	}

	if _, err := s.getTrackedSession(ctx, principal.ApplicationID, browserID); err != nil {
		return StartRecordingResponse{}, err
	}

	started, err := s.client.StartRecording(ctx, browserID, request)
	if err != nil {
		if isNotFoundError(err) {
			_ = s.store.MarkBrowserSessionCompleted(ctx, principal.ApplicationID, browserID, s.now().UTC())
			return StartRecordingResponse{}, ErrBrowserNotFound
		}
		return StartRecordingResponse{}, err
	}

	if err := s.upsertRecordingMetadata(ctx, principal.ApplicationID, browserID, started.Recording); err != nil {
		return StartRecordingResponse{}, fmt.Errorf("persist recording metadata: %w", err)
	}

	return started, nil
}

func (s *Service) StopRecordingForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal, browserID string, recordingID string) (StopRecordingResponse, error) {
	if !s.can(principal, "browsers.write") {
		return StopRecordingResponse{}, ErrForbidden
	}

	if _, err := s.getTrackedSession(ctx, principal.ApplicationID, browserID); err != nil {
		return StopRecordingResponse{}, err
	}

	stopped, err := s.client.StopRecording(ctx, browserID, recordingID)
	if err != nil {
		if isNotFoundError(err) {
			_ = s.store.MarkBrowserSessionCompleted(ctx, principal.ApplicationID, browserID, s.now().UTC())
			return StopRecordingResponse{}, ErrBrowserNotFound
		}
		return StopRecordingResponse{}, err
	}

	if err := s.upsertRecordingMetadata(ctx, principal.ApplicationID, browserID, stopped.Recording); err != nil {
		return StopRecordingResponse{}, fmt.Errorf("persist stopped recording metadata: %w", err)
	}

	return stopped, nil
}

func (s *Service) ListRecordingsForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal, browserID string) ([]Recording, error) {
	if !s.can(principal, "browsers.read") {
		return nil, ErrForbidden
	}

	if _, err := s.getOwnedSession(ctx, principal.ApplicationID, browserID); err != nil {
		return nil, err
	}

	listed, err := s.client.ListRecordings(ctx, browserID)
	if err != nil {
		if isNotFoundError(err) {
			_ = s.store.MarkBrowserSessionCompleted(ctx, principal.ApplicationID, browserID, s.now().UTC())
			return nil, ErrBrowserNotFound
		}
		return nil, err
	}

	for _, recording := range listed.Recordings {
		if metadataErr := s.upsertRecordingMetadata(ctx, principal.ApplicationID, browserID, recording); metadataErr != nil {
			return nil, fmt.Errorf("persist listed recording metadata: %w", metadataErr)
		}
	}

	return listed.Recordings, nil
}

func (s *Service) ExportRecordingForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal, browserID string, recordingID string) (RecordingExport, error) {
	if !s.can(principal, "browsers.read") {
		return RecordingExport{}, ErrForbidden
	}

	if _, err := s.getOwnedSession(ctx, principal.ApplicationID, browserID); err != nil {
		return RecordingExport{}, err
	}

	export, err := s.client.ExportRecording(ctx, browserID, recordingID)
	if err != nil {
		if isNotFoundError(err) {
			_ = s.store.MarkBrowserSessionCompleted(ctx, principal.ApplicationID, browserID, s.now().UTC())
			return RecordingExport{}, ErrBrowserNotFound
		}
		return RecordingExport{}, err
	}

	if err := s.upsertRecordingMetadata(ctx, principal.ApplicationID, browserID, export.Recording); err != nil {
		return RecordingExport{}, fmt.Errorf("persist exported recording metadata: %w", err)
	}

	return export, nil
}

func (s *Service) GetRecordingForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal, recordingID string) (Recording, error) {
	if !s.can(principal, "browsers.read") {
		return Recording{}, ErrForbidden
	}

	metadata, err := s.getOwnedRecordingMetadata(ctx, principal.ApplicationID, recordingID)
	if err != nil {
		return Recording{}, err
	}

	recording, err := s.client.GetRecordingByID(ctx, recordingID)
	if err != nil {
		if isNotFoundError(err) {
			return Recording{}, ErrRecordingNotFound
		}
		return Recording{}, err
	}

	browserID := metadata.ExternalBrowserID
	if strings.TrimSpace(recording.BrowserID) != "" {
		browserID = recording.BrowserID
	}

	if err := s.upsertRecordingMetadata(ctx, principal.ApplicationID, browserID, recording); err != nil {
		return Recording{}, fmt.Errorf("persist recording metadata: %w", err)
	}

	return recording, nil
}

func (s *Service) ExportRecordingByIDForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal, recordingID string) (RecordingExport, error) {
	if !s.can(principal, "browsers.read") {
		return RecordingExport{}, ErrForbidden
	}

	metadata, err := s.getOwnedRecordingMetadata(ctx, principal.ApplicationID, recordingID)
	if err != nil {
		return RecordingExport{}, err
	}

	exported, err := s.client.ExportRecordingByID(ctx, recordingID)
	if err != nil {
		if isNotFoundError(err) {
			return RecordingExport{}, ErrRecordingNotFound
		}
		return RecordingExport{}, err
	}

	browserID := metadata.ExternalBrowserID
	if strings.TrimSpace(exported.Recording.BrowserID) != "" {
		browserID = exported.Recording.BrowserID
	}

	if err := s.upsertRecordingMetadata(ctx, principal.ApplicationID, browserID, exported.Recording); err != nil {
		return RecordingExport{}, fmt.Errorf("persist exported recording metadata: %w", err)
	}

	return exported, nil
}

func (s *Service) ReplayRecordingForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal, recordingID string, request ReplayRecordingRequest) (ReplayRecordingResponse, error) {
	if !s.can(principal, "browsers.write") {
		return ReplayRecordingResponse{}, ErrForbidden
	}

	metadata, err := s.getOwnedRecordingMetadata(ctx, principal.ApplicationID, recordingID)
	if err != nil {
		return ReplayRecordingResponse{}, err
	}

	targetBrowserID := strings.TrimSpace(request.BrowserID)
	if targetBrowserID == "" {
		targetBrowserID = metadata.ExternalBrowserID
	}
	if targetBrowserID == "" {
		return ReplayRecordingResponse{}, ErrBrowserNotFound
	}

	if _, err := s.getTrackedSession(ctx, principal.ApplicationID, targetBrowserID); err != nil {
		return ReplayRecordingResponse{}, err
	}

	replayed, err := s.client.ReplayRecordingByID(ctx, recordingID, ReplayRecordingRequest{
		BrowserID:      targetBrowserID,
		ActionDelayMS:  request.ActionDelayMS,
		TimeoutSeconds: request.TimeoutSeconds,
	})
	if err != nil {
		if isNotFoundError(err) {
			return ReplayRecordingResponse{}, ErrRecordingNotFound
		}
		return ReplayRecordingResponse{}, err
	}

	return replayed, nil
}

func (s *Service) can(principal applications.APIKeyPrincipal, action string) bool {
	return s.authorization.Can(
		authorization.APIKeySubject{
			AppID:     principal.ApplicationID,
			Roles:     []string{"api_key"},
			CanRead:   principal.Permissions.CanRead,
			CanWrite:  principal.Permissions.CanWrite,
			CanDelete: principal.Permissions.CanDelete,
		},
		authorization.BrowserResource{AppID: principal.ApplicationID},
		action,
	)
}

func (s *Service) getTrackedSession(ctx context.Context, applicationID string, browserID string) (data.BrowserSessionRecord, error) {
	session, found, err := s.store.GetBrowserSessionByExternalID(ctx, applicationID, browserID)
	if err != nil {
		return data.BrowserSessionRecord{}, fmt.Errorf("lookup tracked browser session: %w", err)
	}
	if !found || session.Status == "COMPLETED" {
		return data.BrowserSessionRecord{}, ErrBrowserNotFound
	}

	return session, nil
}

func (s *Service) getOwnedSession(ctx context.Context, applicationID string, browserID string) (data.BrowserSessionRecord, error) {
	session, found, err := s.store.GetBrowserSessionByExternalID(ctx, applicationID, browserID)
	if err != nil {
		return data.BrowserSessionRecord{}, fmt.Errorf("lookup browser session: %w", err)
	}
	if !found {
		return data.BrowserSessionRecord{}, ErrBrowserNotFound
	}

	return session, nil
}

func (s *Service) getOwnedRecordingMetadata(ctx context.Context, applicationID string, recordingID string) (data.BrowserRecordingMetadataRecord, error) {
	recordingID = strings.TrimSpace(recordingID)
	if recordingID == "" {
		return data.BrowserRecordingMetadataRecord{}, ErrRecordingNotFound
	}

	metadata, found, err := s.store.GetBrowserRecordingMetadataByRecordingID(ctx, applicationID, recordingID)
	if err != nil {
		return data.BrowserRecordingMetadataRecord{}, fmt.Errorf("lookup browser recording metadata: %w", err)
	}
	if !found {
		return data.BrowserRecordingMetadataRecord{}, ErrRecordingNotFound
	}

	return metadata, nil
}

func mapBrowserToSessionRecord(applicationID string, browser Browser) data.BrowserSessionRecord {
	return data.BrowserSessionRecord{
		ApplicationID:     applicationID,
		ExternalBrowserID: browser.ID,
		CDPURL:            browser.CDPURL,
		CDPHTTPURL:        browser.CDPHTTPURL,
		Headless:          browser.Headless,
		LastActiveAt:      browser.LastActiveAt,
		IdleTimeout:       browser.IdleTimeoutSeconds,
		ExpiresAt:         browser.ExpiresAt,
	}
}

func isNotFoundError(err error) bool {
	var upstreamError *UpstreamError
	if errors.As(err, &upstreamError) {
		return upstreamError.StatusCode == http.StatusNotFound
	}

	return false
}

func (s *Service) upsertRecordingMetadata(ctx context.Context, applicationID string, browserID string, recording Recording) error {
	existing, found, err := s.store.GetBrowserRecordingMetadata(ctx, applicationID, browserID, recording.ID)
	if err != nil {
		return err
	}

	now := s.now().UTC()
	metadataID := ""
	if found {
		metadataID = existing.ID
	} else {
		metadataID, err = security.GeneratePrefixedToken("brc", 14)
		if err != nil {
			return fmt.Errorf("generate browser recording metadata id: %w", err)
		}
	}

	createdAt := recording.CreatedAt
	if createdAt.IsZero() {
		if found {
			createdAt = existing.CreatedAt
		} else {
			createdAt = now
		}
	}

	startedAt := recording.StartedAt
	if startedAt.IsZero() {
		if found {
			startedAt = existing.StartedAt
		} else {
			startedAt = createdAt
		}
	}

	actionCount := recording.ActionCount
	if actionCount == 0 && found {
		actionCount = existing.ActionCount
	}

	return s.store.UpsertBrowserRecordingMetadata(ctx, data.BrowserRecordingMetadataRecord{
		ID:                metadataID,
		ApplicationID:     applicationID,
		ExternalBrowserID: browserID,
		RecordingID:       recording.ID,
		Status:            recording.Status,
		ActionCount:       actionCount,
		CreatedAt:         createdAt,
		StartedAt:         startedAt,
		StoppedAt:         recording.StoppedAt,
		UpdatedAt:         now,
	})
}
