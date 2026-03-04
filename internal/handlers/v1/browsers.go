package v1

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/brian-nunez/bbaas-api/internal/browsers"
	handlererrors "github.com/brian-nunez/bbaas-api/internal/handlers/errors"
	"github.com/labstack/echo/v4"
)

type BrowsersHandler struct {
	browserService *browsers.Service
}

func NewBrowsersHandler(browserService *browsers.Service) *BrowsersHandler {
	return &BrowsersHandler{
		browserService: browserService,
	}
}

func (h *BrowsersHandler) SpawnBrowser(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	request, err := decodeSpawnRequest(c)
	if err != nil {
		response := handlererrors.InvalidRequest().WithMessage("Invalid JSON body").Build()
		return c.JSON(response.HTTPStatusCode, response)
	}

	spawnedBrowser, err := h.browserService.SpawnForAPIKey(c.Request().Context(), principal, request)
	if err != nil {
		return mapBrowserServiceError(err)
	}

	return c.JSON(http.StatusCreated, spawnedBrowser)
}

func (h *BrowsersHandler) ListBrowsers(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	availableBrowsers, err := h.browserService.ListForAPIKey(c.Request().Context(), principal)
	if err != nil {
		return mapBrowserServiceError(err)
	}

	return c.JSON(http.StatusOK, map[string][]browsers.Browser{
		"browsers": availableBrowsers,
	})
}

func (h *BrowsersHandler) GetBrowser(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	browserID := strings.TrimSpace(c.Param("id"))
	browser, err := h.browserService.GetForAPIKey(c.Request().Context(), principal, browserID)
	if err != nil {
		return mapBrowserServiceError(err)
	}

	return c.JSON(http.StatusOK, map[string]browsers.Browser{
		"browser": browser,
	})
}

func (h *BrowsersHandler) KeepAliveBrowser(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	browserID := strings.TrimSpace(c.Param("id"))
	browser, err := h.browserService.KeepAliveForAPIKey(c.Request().Context(), principal, browserID)
	if err != nil {
		return mapBrowserServiceError(err)
	}

	return c.JSON(http.StatusOK, map[string]browsers.Browser{
		"browser": browser,
	})
}

func (h *BrowsersHandler) CloseBrowser(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	browserID := strings.TrimSpace(c.Param("id"))
	err := h.browserService.CloseForAPIKey(c.Request().Context(), principal, browserID)
	if err != nil {
		return mapBrowserServiceError(err)
	}

	return c.NoContent(http.StatusNoContent)
}

func (h *BrowsersHandler) StartRecording(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	browserID := strings.TrimSpace(c.Param("id"))
	request, err := decodeStartRecordingRequest(c)
	if err != nil {
		response := handlererrors.InvalidRequest().WithMessage("Invalid JSON body").Build()
		return c.JSON(response.HTTPStatusCode, response)
	}

	started, err := h.browserService.StartRecordingForAPIKey(c.Request().Context(), principal, browserID, request)
	if err != nil {
		return mapBrowserServiceError(err)
	}

	return c.JSON(http.StatusCreated, started)
}

func (h *BrowsersHandler) StopRecording(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	browserID := strings.TrimSpace(c.Param("id"))
	recordingID := strings.TrimSpace(c.Param("rid"))

	stopped, err := h.browserService.StopRecordingForAPIKey(c.Request().Context(), principal, browserID, recordingID)
	if err != nil {
		return mapBrowserServiceError(err)
	}

	return c.JSON(http.StatusOK, stopped)
}

func (h *BrowsersHandler) ListRecordings(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	browserID := strings.TrimSpace(c.Param("id"))
	recordings, err := h.browserService.ListRecordingsForAPIKey(c.Request().Context(), principal, browserID)
	if err != nil {
		return mapBrowserServiceError(err)
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"recordings": recordings,
	})
}

func (h *BrowsersHandler) ExportRecording(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	browserID := strings.TrimSpace(c.Param("id"))
	recordingID := strings.TrimSpace(c.Param("rid"))
	exported, err := h.browserService.ExportRecordingForAPIKey(c.Request().Context(), principal, browserID, recordingID)
	if err != nil {
		return mapBrowserServiceError(err)
	}

	return c.JSON(http.StatusOK, exported)
}

func (h *BrowsersHandler) GetRecordingByID(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	recordingID := strings.TrimSpace(c.Param("rid"))
	recording, err := h.browserService.GetRecordingForAPIKey(c.Request().Context(), principal, recordingID)
	if err != nil {
		return mapBrowserServiceError(err)
	}

	return c.JSON(http.StatusOK, map[string]interface{}{"recording": recording})
}

func (h *BrowsersHandler) ExportRecordingByID(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	recordingID := strings.TrimSpace(c.Param("rid"))
	exported, err := h.browserService.ExportRecordingByIDForAPIKey(c.Request().Context(), principal, recordingID)
	if err != nil {
		return mapBrowserServiceError(err)
	}

	return c.JSON(http.StatusOK, exported)
}

func (h *BrowsersHandler) ReplayRecordingByID(c echo.Context) error {
	principal, ok := getAPIKeyPrincipal(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "missing API key principal")
	}

	recordingID := strings.TrimSpace(c.Param("rid"))
	request, err := decodeReplayRecordingRequest(c)
	if err != nil {
		response := handlererrors.InvalidRequest().WithMessage("Invalid JSON body").Build()
		return c.JSON(response.HTTPStatusCode, response)
	}

	replayed, err := h.browserService.ReplayRecordingForAPIKey(c.Request().Context(), principal, recordingID, request)
	if err != nil {
		return mapBrowserServiceError(err)
	}

	return c.JSON(http.StatusOK, replayed)
}

func decodeSpawnRequest(c echo.Context) (browsers.SpawnRequest, error) {
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, 1<<20))
	if err != nil {
		return browsers.SpawnRequest{}, fmt.Errorf("read request body: %w", err)
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return browsers.SpawnRequest{}, nil
	}

	var request browsers.SpawnRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return browsers.SpawnRequest{}, fmt.Errorf("decode request body: %w", err)
	}

	return request, nil
}

func decodeStartRecordingRequest(c echo.Context) (browsers.StartRecordingRequest, error) {
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, 1<<20))
	if err != nil {
		return browsers.StartRecordingRequest{}, fmt.Errorf("read request body: %w", err)
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return browsers.StartRecordingRequest{}, nil
	}

	var request browsers.StartRecordingRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return browsers.StartRecordingRequest{}, fmt.Errorf("decode request body: %w", err)
	}

	return request, nil
}

func decodeReplayRecordingRequest(c echo.Context) (browsers.ReplayRecordingRequest, error) {
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, 1<<20))
	if err != nil {
		return browsers.ReplayRecordingRequest{}, fmt.Errorf("read request body: %w", err)
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return browsers.ReplayRecordingRequest{}, nil
	}

	var request browsers.ReplayRecordingRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return browsers.ReplayRecordingRequest{}, fmt.Errorf("decode request body: %w", err)
	}

	return request, nil
}

func mapBrowserServiceError(err error) error {
	if errors.Is(err, browsers.ErrBrowserNotFound) {
		return echo.NewHTTPError(http.StatusNotFound, err.Error())
	}
	if errors.Is(err, browsers.ErrRecordingNotFound) {
		return echo.NewHTTPError(http.StatusNotFound, err.Error())
	}
	if errors.Is(err, browsers.ErrForbidden) {
		return echo.NewHTTPError(http.StatusForbidden, err.Error())
	}

	var upstreamError *browsers.UpstreamError
	if errors.As(err, &upstreamError) {
		return echo.NewHTTPError(upstreamError.StatusCode, upstreamError.Message)
	}

	return err
}
