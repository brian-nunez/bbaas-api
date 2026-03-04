package live

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/brian-nunez/bbaas-api/internal/applications"
	"github.com/brian-nunez/bbaas-api/internal/authorization"
	"github.com/brian-nunez/bbaas-api/internal/browsers"
	"github.com/brian-nunez/bbaas-api/internal/data"
	"github.com/brian-nunez/bbaas-api/internal/security"
)

var (
	ErrLiveSessionNotFound      = errors.New("live session not found")
	ErrLiveSessionForbidden     = errors.New("forbidden")
	ErrLiveSessionExpired       = errors.New("live session expired")
	ErrLiveSessionInvalidState  = errors.New("live session is not in a valid state")
	ErrLiveSessionDecisionReady = errors.New("live session requires accept or decline")
	ErrInvalidLiveSessionInput  = errors.New("invalid live session request")
)

type Service struct {
	store         *data.Store
	browserClient browsers.ManagerClient
	authorizer    *authorization.APIAuthorizer
	runtime       *runtimeManager
	now           func() time.Time
}

func NewService(store *data.Store, browserClient browsers.ManagerClient, authorizer *authorization.APIAuthorizer) *Service {
	return &Service{
		store:         store,
		browserClient: browserClient,
		authorizer:    authorizer,
		runtime:       newRuntimeManager(),
		now:           time.Now,
	}
}

func (s *Service) CreateSessionForAPIKey(ctx context.Context, principal applications.APIKeyPrincipal, request CreateSessionRequest) (Session, error) {
	if !s.can(principal, "browsers.write") {
		return Session{}, ErrLiveSessionForbidden
	}

	browserID := strings.TrimSpace(request.BrowserID)
	if browserID == "" {
		return Session{}, fmt.Errorf("%w: browserId is required", ErrInvalidLiveSessionInput)
	}

	trackedSession, found, err := s.store.GetBrowserSessionByExternalID(ctx, principal.ApplicationID, browserID)
	if err != nil {
		return Session{}, fmt.Errorf("lookup browser session: %w", err)
	}
	if !found || trackedSession.Status == "COMPLETED" {
		return Session{}, browsers.ErrBrowserNotFound
	}

	redirectURL, err := normalizeAbsoluteURL(request.RedirectURL)
	if err != nil {
		return Session{}, fmt.Errorf("%w: invalid redirectUrl: %v", ErrInvalidLiveSessionInput, err)
	}

	startURL := ""
	if strings.TrimSpace(request.StartURL) != "" {
		startURL, err = normalizeAbsoluteURL(request.StartURL)
		if err != nil {
			return Session{}, fmt.Errorf("%w: invalid startUrl: %v", ErrInvalidLiveSessionInput, err)
		}
	}

	redactionMode := strings.TrimSpace(request.RedactionMode)
	if redactionMode == "" {
		redactionMode = "maskInputs"
	}
	includeScroll := true
	if request.IncludeScroll != nil {
		includeScroll = *request.IncludeScroll
	}
	includeKeys := true
	if request.IncludeKeys != nil {
		includeKeys = *request.IncludeKeys
	}

	recordID, err := security.GeneratePrefixedToken("bls", 14)
	if err != nil {
		return Session{}, fmt.Errorf("generate live session id: %w", err)
	}
	sessionID, err := security.GeneratePrefixedToken("lvs", 18)
	if err != nil {
		return Session{}, fmt.Errorf("generate session token: %w", err)
	}

	now := s.now().UTC()
	record := data.BrowserLiveSessionRecord{
		ID:                recordID,
		SessionID:         sessionID,
		ApplicationID:     principal.ApplicationID,
		ExternalBrowserID: browserID,
		StartURL:          startURL,
		RedirectURL:       redirectURL,
		Status:            StatusPending,
		RedactionMode:     redactionMode,
		IncludeScroll:     includeScroll,
		IncludeKeys:       includeKeys,
		CreatedAt:         now,
		DecisionAt:        now.Add(9 * time.Minute),
		ExpiresAt:         now.Add(10 * time.Minute),
	}

	if err := s.store.CreateBrowserLiveSession(ctx, record); err != nil {
		return Session{}, fmt.Errorf("persist live session: %w", err)
	}

	return mapLiveSessionRecord(record), nil
}

func (s *Service) GetViewDataForPublic(ctx context.Context, sessionID string, browserID string, redirectURL string) (ViewData, error) {
	record, err := s.loadPublicSession(ctx, sessionID, browserID, redirectURL)
	if err != nil {
		return ViewData{}, err
	}

	if err := s.ensureRecordingStarted(ctx, &record); err != nil {
		return ViewData{}, err
	}

	return ViewData{Session: mapLiveSessionRecord(record)}, nil
}

func (s *Service) GetStateForPublic(ctx context.Context, sessionID string) (StateResponse, error) {
	record, err := s.loadPublicSession(ctx, sessionID, "", "")
	if err != nil {
		return StateResponse{}, err
	}

	now := s.now().UTC()
	decisionRequired := now.After(record.DecisionAt) && !isTerminalLiveSessionStatus(record.Status)
	expired := now.After(record.ExpiresAt) || record.Status == StatusExpired

	return StateResponse{
		Session:          mapLiveSessionRecord(record),
		DecisionRequired: decisionRequired,
		Expired:          expired,
	}, nil
}

func (s *Service) CaptureFrameForPublic(ctx context.Context, sessionID string) ([]byte, error) {
	record, err := s.loadPublicSession(ctx, sessionID, "", "")
	if err != nil {
		return nil, err
	}

	if err := s.ensureRecordingStarted(ctx, &record); err != nil {
		return nil, err
	}

	if record.Status != StatusRecording {
		return nil, ErrLiveSessionInvalidState
	}

	cdpURL, err := s.getBrowserCDPEndpoint(ctx, record.ExternalBrowserID)
	if err != nil {
		return nil, err
	}

	if _, err := s.browserClient.KeepAlive(ctx, record.ExternalBrowserID); err != nil {
		if isBrowserNotFound(err) {
			return nil, browsers.ErrBrowserNotFound
		}
	}

	frame, err := s.runtime.captureFrame(record.SessionID, cdpURL, record.StartURL)
	if err != nil {
		return nil, err
	}

	return frame, nil
}

func (s *Service) SendInputForPublic(ctx context.Context, sessionID string, request InputRequest) (Session, error) {
	record, err := s.loadPublicSession(ctx, sessionID, "", "")
	if err != nil {
		return Session{}, err
	}

	if err := s.ensureRecordingStarted(ctx, &record); err != nil {
		return Session{}, err
	}

	if record.Status != StatusRecording {
		return Session{}, ErrLiveSessionInvalidState
	}

	if s.now().UTC().After(record.DecisionAt) {
		return Session{}, ErrLiveSessionDecisionReady
	}

	cdpURL, err := s.getBrowserCDPEndpoint(ctx, record.ExternalBrowserID)
	if err != nil {
		return Session{}, err
	}

	if err := s.runtime.sendInput(record.SessionID, cdpURL, record.StartURL, request); err != nil {
		return Session{}, err
	}

	if _, err := s.browserClient.KeepAlive(ctx, record.ExternalBrowserID); err != nil {
		if isBrowserNotFound(err) {
			return Session{}, browsers.ErrBrowserNotFound
		}
	}

	return mapLiveSessionRecord(record), nil
}

func (s *Service) SubmitForPublic(ctx context.Context, sessionID string) (SubmitResponse, error) {
	record, err := s.loadPublicSession(ctx, sessionID, "", "")
	if err != nil {
		return SubmitResponse{}, err
	}

	if record.Status == StatusSubmitted || record.Status == StatusAccepted || record.Status == StatusDeclined {
		return SubmitResponse{Session: mapLiveSessionRecord(record)}, nil
	}

	if err := s.ensureRecordingStarted(ctx, &record); err != nil {
		return SubmitResponse{}, err
	}

	if record.RecordingID == "" {
		return SubmitResponse{}, ErrLiveSessionInvalidState
	}

	stopped, err := s.browserClient.StopRecording(ctx, record.ExternalBrowserID, record.RecordingID)
	if err != nil {
		if isBrowserNotFound(err) {
			return SubmitResponse{}, browsers.ErrBrowserNotFound
		}
		return SubmitResponse{}, err
	}

	now := s.now().UTC()
	record.Status = StatusSubmitted
	record.SubmittedAt = &now
	record.LastError = ""
	if strings.TrimSpace(stopped.Recording.ID) != "" {
		record.RecordingID = stopped.Recording.ID
	}
	if stopped.Recording.StoppedAt != nil {
		record.CompletedAt = stopped.Recording.StoppedAt
	}

	if err := s.store.UpdateBrowserLiveSession(ctx, record); err != nil {
		return SubmitResponse{}, fmt.Errorf("persist submitted live session: %w", err)
	}

	s.runtime.close(record.SessionID)
	_ = s.browserClient.Close(ctx, record.ExternalBrowserID)
	_ = s.store.MarkBrowserSessionCompleted(ctx, record.ApplicationID, record.ExternalBrowserID, now)

	return SubmitResponse{
		Session:     mapLiveSessionRecord(record),
		ActionCount: stopped.ActionCount,
	}, nil
}

func (s *Service) ReplayForPublic(ctx context.Context, sessionID string) (ReplayResponse, error) {
	record, err := s.loadPublicSession(ctx, sessionID, "", "")
	if err != nil {
		return ReplayResponse{}, err
	}

	if record.Status == StatusRecording || record.Status == StatusPending {
		if _, err := s.SubmitForPublic(ctx, sessionID); err != nil {
			return ReplayResponse{}, err
		}
		record, err = s.loadPublicSession(ctx, sessionID, "", "")
		if err != nil {
			return ReplayResponse{}, err
		}
	}

	if record.RecordingID == "" {
		return ReplayResponse{}, ErrLiveSessionInvalidState
	}

	idleTimeoutSeconds := 10 * 60
	spawned, err := s.browserClient.Spawn(ctx, browsers.SpawnRequest{IdleTimeoutSeconds: &idleTimeoutSeconds})
	if err != nil {
		return ReplayResponse{}, err
	}

	targetBrowserID := spawned.Browser.ID
	defer func() {
		_ = s.browserClient.Close(context.Background(), targetBrowserID)
	}()

	replayed, err := s.browserClient.ReplayRecordingByID(ctx, record.RecordingID, browsers.ReplayRecordingRequest{
		BrowserID:      targetBrowserID,
		ActionDelayMS:  100,
		TimeoutSeconds: 540,
	})
	if err != nil {
		record.ReplayError = err.Error()
		record.LastError = err.Error()
		_ = s.store.UpdateBrowserLiveSession(ctx, record)
		return ReplayResponse{}, err
	}

	record.ReplayExecutedActions = &replayed.Replay.ExecutedActions
	record.ReplayFailedActions = &replayed.Replay.FailedActions
	record.ReplayError = strings.Join(replayed.Replay.Errors, "; ")
	record.LastError = ""
	if err := s.store.UpdateBrowserLiveSession(ctx, record); err != nil {
		return ReplayResponse{}, fmt.Errorf("persist replay result: %w", err)
	}

	response := ReplayResponse{Session: mapLiveSessionRecord(record)}
	response.Replay.ExecutedActions = replayed.Replay.ExecutedActions
	response.Replay.FailedActions = replayed.Replay.FailedActions
	response.Replay.Errors = replayed.Replay.Errors

	return response, nil
}

func (s *Service) DecideForPublic(ctx context.Context, sessionID string, decision string) (DecisionResponse, error) {
	decision = strings.ToLower(strings.TrimSpace(decision))
	if decision != DecisionAccepted && decision != DecisionDeclined {
		return DecisionResponse{}, fmt.Errorf("%w: status must be accepted or declined", ErrInvalidLiveSessionInput)
	}

	record, err := s.loadPublicSession(ctx, sessionID, "", "")
	if err != nil {
		return DecisionResponse{}, err
	}

	if record.Status == StatusRecording || record.Status == StatusPending {
		if _, err := s.SubmitForPublic(ctx, sessionID); err != nil {
			return DecisionResponse{}, err
		}
		record, err = s.loadPublicSession(ctx, sessionID, "", "")
		if err != nil {
			return DecisionResponse{}, err
		}
	}

	now := s.now().UTC()
	record.CompletedAt = &now
	s.runtime.close(record.SessionID)

	if decision == DecisionAccepted {
		record.Status = StatusAccepted
	} else {
		record.Status = StatusDeclined
	}

	if err := s.store.UpdateBrowserLiveSession(ctx, record); err != nil {
		return DecisionResponse{}, fmt.Errorf("persist decision: %w", err)
	}

	redirectURL, err := buildRedirectURL(record.RedirectURL, record.SessionID, record.RecordingID, record.Status)
	if err != nil {
		return DecisionResponse{}, err
	}

	return DecisionResponse{
		Session:     mapLiveSessionRecord(record),
		RedirectURL: redirectURL,
	}, nil
}

func (s *Service) loadPublicSession(ctx context.Context, sessionID string, browserID string, redirectURL string) (data.BrowserLiveSessionRecord, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return data.BrowserLiveSessionRecord{}, ErrLiveSessionNotFound
	}

	record, found, err := s.store.GetBrowserLiveSessionBySessionID(ctx, sessionID)
	if err != nil {
		return data.BrowserLiveSessionRecord{}, fmt.Errorf("lookup live session: %w", err)
	}
	if !found {
		return data.BrowserLiveSessionRecord{}, ErrLiveSessionNotFound
	}

	if trimmedBrowserID := strings.TrimSpace(browserID); trimmedBrowserID != "" && trimmedBrowserID != record.ExternalBrowserID {
		return data.BrowserLiveSessionRecord{}, ErrLiveSessionForbidden
	}
	if trimmedRedirectURL := strings.TrimSpace(redirectURL); trimmedRedirectURL != "" && trimmedRedirectURL != record.RedirectURL {
		return data.BrowserLiveSessionRecord{}, ErrLiveSessionForbidden
	}

	if isTerminalLiveSessionStatus(record.Status) {
		return record, nil
	}

	if s.now().UTC().After(record.ExpiresAt) {
		wasRecording := record.Status == StatusRecording
		now := s.now().UTC()
		record.Status = StatusExpired
		record.CompletedAt = &now
		record.LastError = "live session expired"
		if record.RecordingID != "" && wasRecording {
			_, _ = s.browserClient.StopRecording(ctx, record.ExternalBrowserID, record.RecordingID)
		}
		s.runtime.close(record.SessionID)
		_ = s.store.UpdateBrowserLiveSession(ctx, record)
		return data.BrowserLiveSessionRecord{}, ErrLiveSessionExpired
	}

	return record, nil
}

func (s *Service) ensureRecordingStarted(ctx context.Context, record *data.BrowserLiveSessionRecord) error {
	if record.Status == StatusRecording || record.Status == StatusSubmitted || record.Status == StatusAccepted || record.Status == StatusDeclined {
		return nil
	}

	if record.Status != StatusPending {
		return ErrLiveSessionInvalidState
	}

	if _, err := s.browserClient.KeepAlive(ctx, record.ExternalBrowserID); err != nil {
		if isBrowserNotFound(err) {
			return browsers.ErrBrowserNotFound
		}
	}

	started, err := s.browserClient.StartRecording(ctx, record.ExternalBrowserID, browsers.StartRecordingRequest{
		RedactionMode: record.RedactionMode,
		IncludeScroll: boolPtr(record.IncludeScroll),
		IncludeKeys:   boolPtr(record.IncludeKeys),
	})
	if err != nil {
		var upstreamError *browsers.UpstreamError
		if errors.As(err, &upstreamError) && upstreamError.StatusCode == http.StatusConflict {
			listed, listErr := s.browserClient.ListRecordings(ctx, record.ExternalBrowserID)
			if listErr == nil {
				for _, existing := range listed.Recordings {
					if existing.Status != "recording" {
						continue
					}

					record.Status = StatusRecording
					record.RecordingID = existing.ID
					startedAt := existing.StartedAt
					if startedAt.IsZero() {
						startedAt = s.now().UTC()
					}
					record.StartedAt = &startedAt
					if persistErr := s.store.UpdateBrowserLiveSession(ctx, *record); persistErr != nil {
						return fmt.Errorf("persist started live session after conflict: %w", persistErr)
					}
					err = nil
					break
				}
			}
		}
		if err != nil {
			return err
		}
	}

	if record.RecordingID == "" && strings.TrimSpace(started.Recording.ID) == "" {
		return ErrLiveSessionInvalidState
	}

	now := s.now().UTC()
	record.Status = StatusRecording
	if record.StartedAt == nil {
		record.StartedAt = &now
	}
	if strings.TrimSpace(started.Recording.ID) != "" {
		record.RecordingID = started.Recording.ID
	}
	record.LastError = ""

	if err := s.store.UpdateBrowserLiveSession(ctx, *record); err != nil {
		return fmt.Errorf("persist started live session: %w", err)
	}

	return nil
}

func (s *Service) getBrowserCDPEndpoint(ctx context.Context, browserID string) (string, error) {
	browserInfo, err := s.browserClient.Get(ctx, browserID)
	if err != nil {
		if isBrowserNotFound(err) {
			return "", browsers.ErrBrowserNotFound
		}
		return "", err
	}

	cdpURL := strings.TrimSpace(browserInfo.CDPURL)
	if cdpURL != "" {
		return cdpURL, nil
	}

	cdpURL = strings.TrimSpace(browserInfo.CDPHTTPURL)
	if cdpURL == "" {
		return "", fmt.Errorf("browser has no cdp endpoint")
	}

	return cdpURL, nil
}

func (s *Service) can(principal applications.APIKeyPrincipal, action string) bool {
	return s.authorizer.Can(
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

func mapLiveSessionRecord(record data.BrowserLiveSessionRecord) Session {
	return Session{
		SessionID:             record.SessionID,
		BrowserID:             record.ExternalBrowserID,
		StartURL:              record.StartURL,
		RedirectURL:           record.RedirectURL,
		RecordingID:           record.RecordingID,
		Status:                record.Status,
		RedactionMode:         record.RedactionMode,
		IncludeScroll:         record.IncludeScroll,
		IncludeKeys:           record.IncludeKeys,
		CreatedAt:             record.CreatedAt,
		DecisionAt:            record.DecisionAt,
		ExpiresAt:             record.ExpiresAt,
		StartedAt:             record.StartedAt,
		SubmittedAt:           record.SubmittedAt,
		CompletedAt:           record.CompletedAt,
		ReplayExecutedActions: record.ReplayExecutedActions,
		ReplayFailedActions:   record.ReplayFailedActions,
		ReplayError:           record.ReplayError,
		LastError:             record.LastError,
	}
}

func normalizeAbsoluteURL(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("must use http or https")
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("host is required")
	}

	return parsed.String(), nil
}

func buildRedirectURL(baseRedirectURL string, sessionID string, recordingID string, status string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseRedirectURL))
	if err != nil {
		return "", fmt.Errorf("parse redirect URL: %w", err)
	}

	query := parsed.Query()
	query.Set("sessionId", sessionID)
	query.Set("recordingId", recordingID)
	query.Set("status", status)
	parsed.RawQuery = query.Encode()

	return parsed.String(), nil
}

func BuildLiveURL(baseURL string, session Session) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return "", fmt.Errorf("parse base URL: %w", err)
	}

	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/api/v1/browsers/live"
	query := parsed.Query()
	query.Set("browserId", session.BrowserID)
	query.Set("sessionId", session.SessionID)
	query.Set("redirect", session.RedirectURL)
	parsed.RawQuery = query.Encode()

	return parsed.String(), nil
}

func isTerminalLiveSessionStatus(status string) bool {
	return status == StatusAccepted || status == StatusDeclined || status == StatusExpired
}

func boolPtr(value bool) *bool {
	v := value
	return &v
}

func isBrowserNotFound(err error) bool {
	var upstream *browsers.UpstreamError
	if errors.As(err, &upstream) {
		return upstream.StatusCode == 404
	}
	return errors.Is(err, browsers.ErrBrowserNotFound)
}
