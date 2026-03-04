package bbaas

import "time"

type SpawnBrowserRequest struct {
	Headless           *bool `json:"headless,omitempty"`
	IdleTimeoutSeconds *int  `json:"idleTimeoutSeconds,omitempty"`
}

type Browser struct {
	ID                 string    `json:"id"`
	CDPURL             string    `json:"cdpUrl"`
	CDPHTTPURL         string    `json:"cdpHttpUrl"`
	Headless           bool      `json:"headless"`
	CreatedAt          time.Time `json:"createdAt"`
	LastActiveAt       time.Time `json:"lastActiveAt"`
	IdleTimeoutSeconds int       `json:"idleTimeoutSeconds"`
	ExpiresAt          time.Time `json:"expiresAt"`
}

type SpawnBrowserResponse struct {
	Browser            Browser `json:"browser"`
	SpawnTaskProcessID string  `json:"spawnTaskProcessId"`
	SpawnedByWorkerID  int     `json:"spawnedByWorkerId"`
}

type StartRecordingRequest struct {
	RedactionMode string `json:"redactionMode,omitempty"`
	IncludeScroll *bool  `json:"includeScroll,omitempty"`
	IncludeKeys   *bool  `json:"includeKeys,omitempty"`
}

type Recording struct {
	ID          string                 `json:"id"`
	BrowserID   string                 `json:"browserId"`
	Status      string                 `json:"status"`
	CreatedAt   time.Time              `json:"createdAt"`
	StartedAt   time.Time              `json:"startedAt"`
	StoppedAt   *time.Time             `json:"stoppedAt,omitempty"`
	StopReason  string                 `json:"stopReason,omitempty"`
	ActionCount int                    `json:"actionCount,omitempty"`
	Meta        map[string]interface{} `json:"meta,omitempty"`
}

type StartRecordingResponse struct {
	Recording Recording `json:"recording"`
}

type StopRecordingResponse struct {
	Recording   Recording  `json:"recording"`
	ActionCount int        `json:"actionCount"`
	StoppedAt   *time.Time `json:"stoppedAt,omitempty"`
}

type ListRecordingsResponse struct {
	Recordings []Recording `json:"recordings"`
}

type RecordingExport struct {
	Recording Recording                `json:"recording"`
	Actions   []map[string]interface{} `json:"actions"`
}

type ReplayRecordingRequest struct {
	BrowserID      string `json:"browserId,omitempty"`
	ActionDelayMS  int    `json:"actionDelayMs,omitempty"`
	TimeoutSeconds int    `json:"timeoutSeconds,omitempty"`
}

type ReplayRecordingResult struct {
	RecordingID     string   `json:"recordingId"`
	BrowserID       string   `json:"browserId"`
	ExecutedActions int      `json:"executedActions"`
	FailedActions   int      `json:"failedActions"`
	Errors          []string `json:"errors,omitempty"`
}

type ReplayRecordingResponse struct {
	Replay ReplayRecordingResult `json:"replay"`
}

type CreateLiveSessionRequest struct {
	BrowserID     string `json:"browserId"`
	StartURL      string `json:"startUrl,omitempty"`
	RedirectURL   string `json:"redirectUrl"`
	RedactionMode string `json:"redactionMode,omitempty"`
	IncludeScroll *bool  `json:"includeScroll,omitempty"`
	IncludeKeys   *bool  `json:"includeKeys,omitempty"`
}

type LiveSession struct {
	SessionID             string     `json:"sessionId"`
	BrowserID             string     `json:"browserId"`
	StartURL              string     `json:"startUrl,omitempty"`
	RedirectURL           string     `json:"redirectUrl"`
	RecordingID           string     `json:"recordingId,omitempty"`
	Status                string     `json:"status"`
	RedactionMode         string     `json:"redactionMode"`
	IncludeScroll         bool       `json:"includeScroll"`
	IncludeKeys           bool       `json:"includeKeys"`
	CreatedAt             time.Time  `json:"createdAt"`
	DecisionAt            time.Time  `json:"decisionAt"`
	ExpiresAt             time.Time  `json:"expiresAt"`
	StartedAt             *time.Time `json:"startedAt,omitempty"`
	SubmittedAt           *time.Time `json:"submittedAt,omitempty"`
	CompletedAt           *time.Time `json:"completedAt,omitempty"`
	ReplayExecutedActions *int       `json:"replayExecutedActions,omitempty"`
	ReplayFailedActions   *int       `json:"replayFailedActions,omitempty"`
	ReplayError           string     `json:"replayError,omitempty"`
	LastError             string     `json:"lastError,omitempty"`
}

type CreateLiveSessionResponse struct {
	LiveSession LiveSession `json:"liveSession"`
	LiveURL     string      `json:"liveUrl"`
}
