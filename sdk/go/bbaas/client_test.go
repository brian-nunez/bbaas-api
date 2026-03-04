package bbaas

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestClientSpawn(t *testing.T) {
	t.Parallel()

	httpClient := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.Method == http.MethodPost && request.URL.Path == "/api/v1/browsers" {
			if request.Header.Get("Authorization") != "Bearer bbaas_token" {
				return jsonResponse(http.StatusUnauthorized, `{"error":{"error_message":"unauthorized"}}`), nil
			}

			return jsonResponse(http.StatusCreated, `{"browser":{"id":"brw_1"}}`), nil
		}

		return jsonResponse(http.StatusNotFound, `{}`), nil
	})}

	client, err := NewClient("http://bbaas.local", WithHTTPClient(httpClient), WithAPIToken("bbaas_token"))
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	spawned, err := client.SpawnBrowser(context.Background(), SpawnBrowserRequest{})
	if err != nil {
		t.Fatalf("spawn browser: %v", err)
	}
	if spawned.Browser.ID != "brw_1" {
		t.Fatalf("expected browser id brw_1, got %q", spawned.Browser.ID)
	}
}

func TestClientRequiresTokenForProtectedEndpoints(t *testing.T) {
	t.Parallel()

	client, err := NewClient("http://localhost:8080")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	_, err = client.SpawnBrowser(context.Background(), SpawnBrowserRequest{})
	if err == nil || err.Error() != "API token is required for this endpoint" {
		t.Fatalf("expected missing token error, got %v", err)
	}
}

func TestClientRecordingEndpoints(t *testing.T) {
	t.Parallel()

	httpClient := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.Header.Get("Authorization") != "Bearer bbaas_token" {
			return jsonResponse(http.StatusUnauthorized, `{"error":{"error_message":"unauthorized"}}`), nil
		}

		switch {
		case request.Method == http.MethodPost && request.URL.Path == "/api/v1/browsers/brw_1/recordings":
			return jsonResponse(http.StatusCreated, `{"recording":{"id":"rec_1","browserId":"brw_1","status":"recording"}}`), nil
		case request.Method == http.MethodGet && request.URL.Path == "/api/v1/browsers/brw_1/recordings":
			return jsonResponse(http.StatusOK, `{"recordings":[{"id":"rec_1","status":"recording"}]}`), nil
		case request.Method == http.MethodGet && request.URL.Path == "/api/v1/browsers/brw_1/recordings/rec_1/export":
			return jsonResponse(http.StatusOK, `{"recording":{"id":"rec_1","status":"stopped"},"actions":[]}`), nil
		case request.Method == http.MethodPost && request.URL.Path == "/api/v1/browsers/brw_1/recordings/rec_1/stop":
			return jsonResponse(http.StatusOK, `{"recording":{"id":"rec_1","status":"stopped"},"actionCount":3}`), nil
		case request.Method == http.MethodGet && request.URL.Path == "/api/v1/recordings/rec_1":
			return jsonResponse(http.StatusOK, `{"recording":{"id":"rec_1","browserId":"brw_1","status":"stopped"}}`), nil
		case request.Method == http.MethodGet && request.URL.Path == "/api/v1/recordings/rec_1/export":
			return jsonResponse(http.StatusOK, `{"recording":{"id":"rec_1","status":"stopped"},"actions":[]}`), nil
		case request.Method == http.MethodPost && request.URL.Path == "/api/v1/recordings/rec_1/replay":
			return jsonResponse(http.StatusOK, `{"replay":{"recordingId":"rec_1","browserId":"brw_target","executedActions":8,"failedActions":0}}`), nil
		case request.Method == http.MethodPost && request.URL.Path == "/api/v1/browsers/live/sessions":
			return jsonResponse(http.StatusCreated, `{"liveSession":{"sessionId":"lvs_1","browserId":"brw_1","status":"pending"},"liveUrl":"https://api.example.com/api/v1/browsers/live?browserId=brw_1&sessionId=lvs_1"}`), nil
		default:
			return jsonResponse(http.StatusNotFound, `{}`), nil
		}
	})}

	client, err := NewClient("http://bbaas.local", WithHTTPClient(httpClient), WithAPIToken("bbaas_token"))
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	started, err := client.StartRecording(context.Background(), "brw_1", StartRecordingRequest{})
	if err != nil {
		t.Fatalf("start recording: %v", err)
	}
	if started.Recording.ID != "rec_1" {
		t.Fatalf("expected recording id rec_1, got %q", started.Recording.ID)
	}

	recordings, err := client.ListRecordings(context.Background(), "brw_1")
	if err != nil {
		t.Fatalf("list recordings: %v", err)
	}
	if len(recordings) != 1 || recordings[0].ID != "rec_1" {
		t.Fatalf("unexpected recordings payload: %+v", recordings)
	}

	exported, err := client.ExportRecording(context.Background(), "brw_1", "rec_1")
	if err != nil {
		t.Fatalf("export recording: %v", err)
	}
	if exported.Recording.Status != "stopped" {
		t.Fatalf("expected exported recording status stopped, got %q", exported.Recording.Status)
	}

	stopped, err := client.StopRecording(context.Background(), "brw_1", "rec_1")
	if err != nil {
		t.Fatalf("stop recording: %v", err)
	}
	if stopped.ActionCount != 3 {
		t.Fatalf("expected actionCount=3, got %d", stopped.ActionCount)
	}

	recording, err := client.GetRecording(context.Background(), "rec_1")
	if err != nil {
		t.Fatalf("get recording by id: %v", err)
	}
	if recording.BrowserID != "brw_1" {
		t.Fatalf("expected recording browser brw_1, got %q", recording.BrowserID)
	}

	exportByID, err := client.ExportRecordingByID(context.Background(), "rec_1")
	if err != nil {
		t.Fatalf("export recording by id: %v", err)
	}
	if exportByID.Recording.ID != "rec_1" {
		t.Fatalf("expected export recording id rec_1, got %q", exportByID.Recording.ID)
	}

	replayResponse, err := client.ReplayRecording(context.Background(), "rec_1", ReplayRecordingRequest{
		BrowserID: "brw_target",
	})
	if err != nil {
		t.Fatalf("replay recording by id: %v", err)
	}
	if replayResponse.Replay.ExecutedActions != 8 {
		t.Fatalf("expected 8 executed actions, got %d", replayResponse.Replay.ExecutedActions)
	}

	liveSession, err := client.CreateLiveSession(context.Background(), CreateLiveSessionRequest{
		BrowserID:   "brw_1",
		StartURL:    "https://a11y.b8z.me",
		RedirectURL: "https://app.example.com/api/ingest",
	})
	if err != nil {
		t.Fatalf("create live session: %v", err)
	}
	if liveSession.LiveSession.SessionID != "lvs_1" {
		t.Fatalf("expected session id lvs_1, got %q", liveSession.LiveSession.SessionID)
	}
	if liveSession.LiveURL == "" {
		t.Fatalf("expected non-empty live URL")
	}
}

type roundTripFunc func(request *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func jsonResponse(statusCode int, payload string) *http.Response {
	return &http.Response{
		StatusCode: statusCode,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(payload)),
	}
}
