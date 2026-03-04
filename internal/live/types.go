package live

import "time"

const (
	StatusPending   = "pending"
	StatusRecording = "recording"
	StatusSubmitted = "submitted"
	StatusAccepted  = "accepted"
	StatusDeclined  = "declined"
	StatusExpired   = "expired"
)

const (
	DecisionAccepted = "accepted"
	DecisionDeclined = "declined"
)

type CreateSessionRequest struct {
	BrowserID     string `json:"browserId"`
	StartURL      string `json:"startUrl,omitempty"`
	RedirectURL   string `json:"redirectUrl"`
	RedactionMode string `json:"redactionMode,omitempty"`
	IncludeScroll *bool  `json:"includeScroll,omitempty"`
	IncludeKeys   *bool  `json:"includeKeys,omitempty"`
}

type Session struct {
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

type CreateSessionResponse struct {
	LiveSession Session `json:"liveSession"`
	LiveURL     string  `json:"liveUrl"`
}

type ViewData struct {
	Session Session `json:"session"`
}

type StateResponse struct {
	Session          Session `json:"session"`
	DecisionRequired bool    `json:"decisionRequired"`
	Expired          bool    `json:"expired"`
}

type InputRequest struct {
	Type       string  `json:"type"`
	X          float64 `json:"x,omitempty"`
	Y          float64 `json:"y,omitempty"`
	Button     string  `json:"button,omitempty"`
	ClickCount int     `json:"clickCount,omitempty"`
	DeltaX     float64 `json:"deltaX,omitempty"`
	DeltaY     float64 `json:"deltaY,omitempty"`
	Key        string  `json:"key,omitempty"`
	Text       string  `json:"text,omitempty"`
	URL        string  `json:"url,omitempty"`
}

type SubmitResponse struct {
	Session     Session `json:"session"`
	ActionCount int     `json:"actionCount"`
}

type ReplayResponse struct {
	Session Session `json:"session"`
	Replay  struct {
		ExecutedActions int      `json:"executedActions"`
		FailedActions   int      `json:"failedActions"`
		Errors          []string `json:"errors,omitempty"`
	} `json:"replay"`
}

type DecisionRequest struct {
	Status string `json:"status"`
}

type DecisionResponse struct {
	Session     Session `json:"session"`
	RedirectURL string  `json:"redirectUrl"`
}
