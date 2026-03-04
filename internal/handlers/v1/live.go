package v1

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"

	"github.com/brian-nunez/bbaas-api/internal/browsers"
	handlererrors "github.com/brian-nunez/bbaas-api/internal/handlers/errors"
	"github.com/brian-nunez/bbaas-api/internal/live"
	"github.com/labstack/echo/v4"
)

type LiveHandler struct {
	liveService *live.Service
}

func NewLiveHandler(liveService *live.Service) *LiveHandler {
	return &LiveHandler{liveService: liveService}
}

func (h *LiveHandler) CreateSession(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	request, err := decodeCreateLiveSessionRequest(c)
	if err != nil {
		response := handlererrors.InvalidRequest().WithMessage("Invalid JSON body").Build()
		return c.JSON(response.HTTPStatusCode, response)
	}

	session, err := h.liveService.CreateSessionForAPIKey(c.Request().Context(), principal, request)
	if err != nil {
		return mapLiveServiceError(err)
	}

	baseURL := fmt.Sprintf("%s://%s", c.Scheme(), c.Request().Host)
	liveURL, err := live.BuildLiveURL(baseURL, session)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusCreated, live.CreateSessionResponse{
		LiveSession: session,
		LiveURL:     liveURL,
	})
}

func (h *LiveHandler) ShowPage(c echo.Context) error {
	sessionID := strings.TrimSpace(c.QueryParam("sessionId"))
	browserID := strings.TrimSpace(c.QueryParam("browserId"))
	redirectURL := strings.TrimSpace(c.QueryParam("redirect"))

	viewData, err := h.liveService.GetViewDataForPublic(c.Request().Context(), sessionID, browserID, redirectURL)
	if err != nil {
		if errors.Is(err, live.ErrLiveSessionNotFound) {
			return c.HTML(http.StatusNotFound, "<h1>Live session not found</h1>")
		}
		if errors.Is(err, live.ErrLiveSessionForbidden) {
			return c.HTML(http.StatusForbidden, "<h1>Live session access denied</h1>")
		}
		if errors.Is(err, live.ErrLiveSessionExpired) {
			return c.HTML(http.StatusGone, "<h1>Live session expired</h1>")
		}
		return c.HTML(http.StatusInternalServerError, "<h1>Live session failed to initialize</h1><pre>"+html.EscapeString(err.Error())+"</pre>")
	}

	htmlBody, err := renderLivePage(viewData.Session)
	if err != nil {
		return err
	}

	return c.HTML(http.StatusOK, htmlBody)
}

func (h *LiveHandler) State(c echo.Context) error {
	sessionID := strings.TrimSpace(c.QueryParam("sessionId"))
	state, err := h.liveService.GetStateForPublic(c.Request().Context(), sessionID)
	if err != nil {
		return mapLiveServiceError(err)
	}

	return c.JSON(http.StatusOK, state)
}

func (h *LiveHandler) Frame(c echo.Context) error {
	sessionID := strings.TrimSpace(c.QueryParam("sessionId"))
	frame, err := h.liveService.CaptureFrameForPublic(c.Request().Context(), sessionID)
	if err != nil {
		return mapLiveServiceError(err)
	}

	return c.Blob(http.StatusOK, "image/jpeg", frame)
}

func (h *LiveHandler) Input(c echo.Context) error {
	sessionID := strings.TrimSpace(c.QueryParam("sessionId"))
	request, err := decodeLiveInputRequest(c)
	if err != nil {
		response := handlererrors.InvalidRequest().WithMessage("Invalid JSON body").Build()
		return c.JSON(response.HTTPStatusCode, response)
	}

	session, err := h.liveService.SendInputForPublic(c.Request().Context(), sessionID, request)
	if err != nil {
		return mapLiveServiceError(err)
	}

	return c.JSON(http.StatusOK, map[string]any{"session": session})
}

func (h *LiveHandler) Submit(c echo.Context) error {
	sessionID := strings.TrimSpace(c.QueryParam("sessionId"))
	submitted, err := h.liveService.SubmitForPublic(c.Request().Context(), sessionID)
	if err != nil {
		return mapLiveServiceError(err)
	}

	return c.JSON(http.StatusOK, submitted)
}

func (h *LiveHandler) Replay(c echo.Context) error {
	sessionID := strings.TrimSpace(c.QueryParam("sessionId"))
	replayed, err := h.liveService.ReplayForPublic(c.Request().Context(), sessionID)
	if err != nil {
		return mapLiveServiceError(err)
	}

	return c.JSON(http.StatusOK, replayed)
}

func (h *LiveHandler) Decide(c echo.Context) error {
	sessionID := strings.TrimSpace(c.QueryParam("sessionId"))
	request, err := decodeLiveDecisionRequest(c)
	if err != nil {
		response := handlererrors.InvalidRequest().WithMessage("Invalid JSON body").Build()
		return c.JSON(response.HTTPStatusCode, response)
	}

	decision, err := h.liveService.DecideForPublic(c.Request().Context(), sessionID, request.Status)
	if err != nil {
		return mapLiveServiceError(err)
	}

	return c.JSON(http.StatusOK, decision)
}

func decodeCreateLiveSessionRequest(c echo.Context) (live.CreateSessionRequest, error) {
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, 1<<20))
	if err != nil {
		return live.CreateSessionRequest{}, fmt.Errorf("read request body: %w", err)
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return live.CreateSessionRequest{}, fmt.Errorf("request body is required")
	}

	var request live.CreateSessionRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return live.CreateSessionRequest{}, fmt.Errorf("decode request body: %w", err)
	}

	return request, nil
}

func decodeLiveInputRequest(c echo.Context) (live.InputRequest, error) {
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, 1<<20))
	if err != nil {
		return live.InputRequest{}, fmt.Errorf("read request body: %w", err)
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return live.InputRequest{}, fmt.Errorf("request body is required")
	}

	var request live.InputRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return live.InputRequest{}, fmt.Errorf("decode request body: %w", err)
	}

	return request, nil
}

func decodeLiveDecisionRequest(c echo.Context) (live.DecisionRequest, error) {
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, 1<<20))
	if err != nil {
		return live.DecisionRequest{}, fmt.Errorf("read request body: %w", err)
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return live.DecisionRequest{}, fmt.Errorf("request body is required")
	}

	var request live.DecisionRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return live.DecisionRequest{}, fmt.Errorf("decode request body: %w", err)
	}

	return request, nil
}

func mapLiveServiceError(err error) error {
	if errors.Is(err, live.ErrInvalidLiveSessionInput) {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	if errors.Is(err, live.ErrLiveSessionNotFound) {
		return echo.NewHTTPError(http.StatusNotFound, err.Error())
	}
	if errors.Is(err, live.ErrLiveSessionForbidden) || errors.Is(err, browsers.ErrForbidden) {
		return echo.NewHTTPError(http.StatusForbidden, err.Error())
	}
	if errors.Is(err, live.ErrLiveSessionExpired) {
		return echo.NewHTTPError(http.StatusGone, err.Error())
	}
	if errors.Is(err, live.ErrLiveSessionDecisionReady) || errors.Is(err, live.ErrLiveSessionInvalidState) {
		return echo.NewHTTPError(http.StatusConflict, err.Error())
	}
	if errors.Is(err, browsers.ErrBrowserNotFound) {
		return echo.NewHTTPError(http.StatusNotFound, err.Error())
	}

	var upstreamError *browsers.UpstreamError
	if errors.As(err, &upstreamError) {
		return echo.NewHTTPError(upstreamError.StatusCode, upstreamError.Message)
	}

	return err
}

const livePageHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>BBaaS Live Recording</title>
  <style>
    :root {
      --bg: #0b1118;
      --panel: #121d2a;
      --panel-2: #0f1722;
      --text: #e8edf4;
      --muted: #9fb0c3;
      --accent: #44d0a6;
      --accent-2: #2fb4ff;
      --danger: #ff6b6b;
      --border: #223447;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      font-family: ui-sans-serif, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      color: var(--text);
      background:
        radial-gradient(circle at 20% 0%, rgba(68,208,166,.15), transparent 40%),
        radial-gradient(circle at 85% 100%, rgba(47,180,255,.16), transparent 40%),
        linear-gradient(180deg, #0b1118, #0a0f15);
      min-height: 100vh;
      display: flex;
      flex-direction: column;
    }
    .topbar {
      padding: 14px 18px;
      border-bottom: 1px solid var(--border);
      background: rgba(16, 26, 39, .9);
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 16px;
      flex-wrap: wrap;
      position: sticky;
      top: 0;
      z-index: 10;
    }
    .meta { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
    .pill {
      border: 1px solid var(--border);
      border-radius: 999px;
      padding: 4px 10px;
      font-size: 12px;
      color: var(--muted);
      background: rgba(6,10,15,.5);
    }
    .pill.status-recording { color: #9de9cf; border-color: #2f5a4e; }
    .pill.status-submitted { color: #ffd89a; border-color: #6a5735; }
    .pill.status-accepted { color: #9de9cf; border-color: #2f5a4e; }
    .pill.status-declined, .pill.status-expired { color: #ffb4b4; border-color: #6a3c3c; }
    .actions { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
    button {
      background: var(--panel);
      color: var(--text);
      border: 1px solid var(--border);
      border-radius: 10px;
      padding: 9px 14px;
      font-size: 13px;
      cursor: pointer;
    }
    button.primary { background: linear-gradient(180deg, #30baeb, #228fbb); border-color: #2b8dad; }
    button.success { background: linear-gradient(180deg, #3cc29a, #2f9477); border-color: #2d856b; }
    button.danger { background: linear-gradient(180deg, #df6868, #a84949); border-color: #a14747; }
    button:disabled { opacity: .45; cursor: default; }
    .main {
      padding: 14px;
      display: grid;
      grid-template-columns: 1fr;
      gap: 12px;
      flex: 1;
    }
    .viewport-wrap {
      background: var(--panel-2);
      border: 1px solid var(--border);
      border-radius: 14px;
      overflow: hidden;
      min-height: 420px;
      display: flex;
      align-items: center;
      justify-content: center;
      position: relative;
    }
    #liveFrame {
      max-width: 100%;
      max-height: calc(100vh - 220px);
      user-select: none;
      touch-action: none;
      background: #0a0f15;
    }
    .hint {
      font-size: 12px;
      color: var(--muted);
      padding: 6px 2px 2px;
    }
    #decisionOverlay {
      position: fixed;
      inset: 0;
      background: rgba(2, 5, 8, .72);
      display: none;
      align-items: center;
      justify-content: center;
      z-index: 25;
      padding: 16px;
    }
    .decision-card {
      width: min(560px, 100%);
      border-radius: 16px;
      border: 1px solid var(--border);
      background: #0f1722;
      padding: 18px;
      box-shadow: 0 20px 60px rgba(0,0,0,.35);
    }
    .decision-card h2 {
      margin: 0;
      font-size: 18px;
    }
    .decision-card p {
      color: var(--muted);
      font-size: 14px;
      line-height: 1.45;
      margin: 10px 0 16px;
    }
    .decision-actions { display: flex; gap: 10px; flex-wrap: wrap; }
    #statusLine {
      color: var(--muted);
      font-size: 13px;
      min-height: 20px;
    }
    @media (max-width: 900px) {
      .topbar { padding: 12px; }
      .main { padding: 10px; }
      .viewport-wrap { min-height: 280px; }
    }
  </style>
</head>
<body>
  <div class="topbar">
    <div class="meta">
      <span class="pill" id="statusPill"></span>
      <span class="pill" id="timerPill"></span>
      <span class="pill">Session: <span id="sessionLabel"></span></span>
      <span class="pill">Browser: <span id="browserLabel"></span></span>
    </div>
    <div class="actions">
      <button id="submitBtn" class="primary">Submit Recording</button>
      <button id="replayBtn">Replay In Fresh Browser</button>
      <button id="acceptBtn" class="success">Accept</button>
      <button id="declineBtn" class="danger">Decline</button>
    </div>
  </div>

  <div class="main">
    <div class="viewport-wrap">
      <img id="liveFrame" alt="Live browser" />
    </div>
    <div id="statusLine">Connecting to browser...</div>
    <div class="hint">
      Click inside the viewport to focus and type. Recording starts automatically on page load.
      At 9 minutes you must accept or decline.
    </div>
  </div>

  <div id="decisionOverlay">
    <div class="decision-card">
      <h2>Time to decide</h2>
      <p>
        This session reached the decision point. You must accept or decline now.
        If accepted, you will be redirected back with session data.
      </p>
      <div class="decision-actions">
        <button id="overlayAccept" class="success">Accept</button>
        <button id="overlayDecline" class="danger">Decline</button>
      </div>
    </div>
  </div>

  <script id="bbaasLiveSessionJson" type="application/json">__SESSION_JSON__</script>
  <script>
    const session = JSON.parse(document.getElementById("bbaasLiveSessionJson").textContent || "{}");
    const sessionId = session.sessionId;
    const frameEl = document.getElementById("liveFrame");
    const statusLineEl = document.getElementById("statusLine");
    const statusPillEl = document.getElementById("statusPill");
    const timerPillEl = document.getElementById("timerPill");
    const submitBtn = document.getElementById("submitBtn");
    const replayBtn = document.getElementById("replayBtn");
    const acceptBtn = document.getElementById("acceptBtn");
    const declineBtn = document.getElementById("declineBtn");
    const decisionOverlay = document.getElementById("decisionOverlay");
    const overlayAccept = document.getElementById("overlayAccept");
    const overlayDecline = document.getElementById("overlayDecline");

    document.getElementById("sessionLabel").textContent = session.sessionId;
    document.getElementById("browserLabel").textContent = session.browserId;

    let interactive = true;
    let framePollTimer = null;
    let statePollTimer = null;
    let objectURL = "";
    let decisionShown = false;

    function setStatusLine(text) {
      statusLineEl.textContent = text;
    }

    function setStatus(status) {
      statusPillEl.className = "pill status-" + status;
      statusPillEl.textContent = "Status: " + status;
    }

    function updateButtons() {
      const status = session.status;
      const isRecording = status === "recording";
      submitBtn.disabled = !isRecording;
      replayBtn.disabled = status !== "submitted";
      const final = status === "accepted" || status === "declined" || status === "expired";
      acceptBtn.disabled = final;
      declineBtn.disabled = final;
      if (final) {
        interactive = false;
      }
    }

    function msToClock(ms) {
      const totalSec = Math.max(0, Math.floor(ms / 1000));
      const m = Math.floor(totalSec / 60);
      const s = totalSec % 60;
      return String(m).padStart(2, "0") + ":" + String(s).padStart(2, "0");
    }

    function refreshTimer() {
      const now = Date.now();
      const expiresAt = new Date(session.expiresAt).getTime();
      const decisionAt = new Date(session.decisionAt).getTime();
      timerPillEl.textContent = "Remaining: " + msToClock(expiresAt - now);
      if (!decisionShown && now >= decisionAt && session.status !== "accepted" && session.status !== "declined") {
        showDecisionOverlay();
      }
    }

    function showDecisionOverlay() {
      decisionShown = true;
      decisionOverlay.style.display = "flex";
      interactive = false;
      setStatusLine("Decision required: accept or decline.");
    }

    async function callJSON(url, method, body) {
      const response = await fetch(url, {
        method,
        headers: { "content-type": "application/json" },
        body: body ? JSON.stringify(body) : undefined,
      });
	      if (!response.ok) {
	        let message = response.statusText;
	        try {
	          const parsed = await response.json();
	          if (parsed && parsed.error && parsed.error.error_message) {
	            message = parsed.error.error_message;
	          }
	        } catch (_) {}
	        throw new Error(message);
	      }
      return await response.json();
    }

    async function pollFrame() {
      if (!interactive) {
        return;
      }
      try {
	        const response = await fetch("/api/v1/browsers/live/frame?sessionId=" + encodeURIComponent(sessionId) + "&t=" + Date.now(), {
          cache: "no-store",
        });
        if (!response.ok) {
          if (response.status === 409 || response.status === 410) {
            interactive = false;
            return;
          }
          throw new Error("failed frame request");
        }

        const blob = await response.blob();
        if (objectURL) {
          URL.revokeObjectURL(objectURL);
        }
        objectURL = URL.createObjectURL(blob);
        frameEl.src = objectURL;
	      } catch (err) {
	        setStatusLine("Frame error: " + err.message);
	      }
	    }

    function mapMouseButton(eventButton) {
      if (eventButton === 1) return "middle";
      if (eventButton === 2) return "right";
      return "left";
    }

    async function sendInput(payload) {
      if (!interactive) {
        return;
      }
      try {
	        await callJSON("/api/v1/browsers/live/input?sessionId=" + encodeURIComponent(sessionId), "POST", payload);
	      } catch (err) {
	        setStatusLine("Input error: " + err.message);
	      }
	    }

    function eventCoords(event) {
      const rect = frameEl.getBoundingClientRect();
      const width = frameEl.naturalWidth || rect.width;
      const height = frameEl.naturalHeight || rect.height;
      if (!width || !height || !rect.width || !rect.height) {
        return { x: 0, y: 0 };
      }
      const x = ((event.clientX - rect.left) / rect.width) * width;
      const y = ((event.clientY - rect.top) / rect.height) * height;
      return { x, y };
    }

    frameEl.addEventListener("click", (event) => {
      const { x, y } = eventCoords(event);
      sendInput({ type: "click", x, y, button: mapMouseButton(event.button), clickCount: 1 });
    });

    frameEl.addEventListener("dblclick", (event) => {
      const { x, y } = eventCoords(event);
      sendInput({ type: "dblclick", x, y, button: mapMouseButton(event.button), clickCount: 2 });
    });

    frameEl.addEventListener("wheel", (event) => {
      event.preventDefault();
      sendInput({ type: "wheel", deltaX: event.deltaX, deltaY: event.deltaY });
    }, { passive: false });

    function keyToPlaywright(event) {
      const map = {
        " ": "Space",
        "ArrowLeft": "ArrowLeft",
        "ArrowRight": "ArrowRight",
        "ArrowUp": "ArrowUp",
        "ArrowDown": "ArrowDown",
        "Escape": "Escape",
        "Backspace": "Backspace",
        "Delete": "Delete",
        "Enter": "Enter",
        "Tab": "Tab",
        "Home": "Home",
        "End": "End",
        "PageUp": "PageUp",
        "PageDown": "PageDown"
      };
      return map[event.key] || event.key;
    }

    document.addEventListener("keydown", (event) => {
      if (!interactive) {
        return;
      }
      if (event.target && ["INPUT", "TEXTAREA"].includes(event.target.tagName)) {
        return;
      }

      if (!event.ctrlKey && !event.metaKey && !event.altKey && event.key.length === 1) {
        event.preventDefault();
        sendInput({ type: "type", text: event.key });
        return;
      }

      const key = keyToPlaywright(event);
      if (!key) {
        return;
      }
      event.preventDefault();
      sendInput({ type: "press", key });
    });

    submitBtn.addEventListener("click", async () => {
      try {
        setStatusLine("Stopping recording...");
	        const result = await callJSON("/api/v1/browsers/live/submit?sessionId=" + encodeURIComponent(sessionId), "POST");
	        Object.assign(session, result.session);
	        interactive = false;
	        setStatus(session.status);
	        updateButtons();
	        setStatusLine("Recording submitted. Actions: " + result.actionCount);
	      } catch (err) {
	        setStatusLine("Submit failed: " + err.message);
	      }
	    });

    replayBtn.addEventListener("click", async () => {
      try {
        setStatusLine("Running replay in a fresh browser...");
	        const result = await callJSON("/api/v1/browsers/live/replay?sessionId=" + encodeURIComponent(sessionId), "POST");
	        Object.assign(session, result.session);
	        updateButtons();
	        setStatusLine("Replay done. Executed " + result.replay.executedActions + ", failed " + result.replay.failedActions);
	      } catch (err) {
	        setStatusLine("Replay failed: " + err.message);
	      }
	    });

    async function decide(status) {
      try {
	        setStatusLine("Marking session as " + status + "...");
	        const result = await callJSON("/api/v1/browsers/live/decision?sessionId=" + encodeURIComponent(sessionId), "POST", { status });
	        Object.assign(session, result.session);
	        setStatus(session.status);
	        updateButtons();
	        window.location.href = result.redirectUrl;
	      } catch (err) {
	        setStatusLine("Decision failed: " + err.message);
	      }
	    }

    acceptBtn.addEventListener("click", () => decide("accepted"));
    declineBtn.addEventListener("click", () => decide("declined"));
    overlayAccept.addEventListener("click", () => decide("accepted"));
    overlayDecline.addEventListener("click", () => decide("declined"));

    async function pollState() {
      try {
	        const state = await callJSON("/api/v1/browsers/live/state?sessionId=" + encodeURIComponent(sessionId), "GET");
	        Object.assign(session, state.session);
	        setStatus(session.status);
	        updateButtons();
	        if (state.decisionRequired && !decisionShown) {
	          showDecisionOverlay();
	        }
	      } catch (err) {
	        setStatusLine("State error: " + err.message);
	      }
	    }

    function startLoops() {
      setStatus(session.status);
      updateButtons();
      refreshTimer();
      framePollTimer = setInterval(pollFrame, 320);
      statePollTimer = setInterval(pollState, 3500);
      setInterval(refreshTimer, 1000);
      pollFrame();
      pollState();
    }

    startLoops();
  </script>
</body>
</html>`

func renderLivePage(session live.Session) (string, error) {
	sessionJSON, err := json.Marshal(session)
	if err != nil {
		return "", fmt.Errorf("marshal live session JSON: %w", err)
	}

	return strings.Replace(livePageHTML, "__SESSION_JSON__", string(sessionJSON), 1), nil
}
