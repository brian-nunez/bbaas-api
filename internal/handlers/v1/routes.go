package v1

import (
	"github.com/brian-nunez/bbaas-api/internal/applications"
	"github.com/brian-nunez/bbaas-api/internal/browsers"
	"github.com/brian-nunez/bbaas-api/internal/dashboard"
	uihandlers "github.com/brian-nunez/bbaas-api/internal/handlers/v1/ui"
	"github.com/brian-nunez/bbaas-api/internal/live"
	"github.com/brian-nunez/bbaas-api/internal/users"
	"github.com/labstack/echo/v4"
)

type Dependencies struct {
	UsersService        *users.Service
	ApplicationsService *applications.Service
	BrowserService      *browsers.Service
	DashboardService    *dashboard.Service
	LiveService         *live.Service
}

func RegisterRoutes(e *echo.Echo, dependencies Dependencies) {
	e.Use(uihandlers.SessionMiddleware(dependencies.UsersService))

	uiHandler := uihandlers.NewHandler(
		dependencies.UsersService,
		dependencies.ApplicationsService,
		dependencies.DashboardService,
	)

	browsersHandler := NewBrowsersHandler(dependencies.BrowserService)
	liveHandler := NewLiveHandler(dependencies.LiveService)
	apiKeyMiddleware := APIKeyAuthMiddleware(dependencies.ApplicationsService)

	e.GET("/", uiHandler.Home)
	e.GET("/register", uiHandler.ShowRegister, uihandlers.RequireGuest)
	e.POST("/register", uiHandler.Register, uihandlers.RequireGuest)
	e.GET("/login", uiHandler.ShowLogin, uihandlers.RequireGuest)
	e.POST("/login", uiHandler.Login, uihandlers.RequireGuest)
	e.POST("/logout", uiHandler.Logout, uihandlers.RequireAuth)

	e.GET("/dashboard", uiHandler.Dashboard, uihandlers.RequireAuth)
	e.POST("/dashboard/applications", uiHandler.CreateApplication, uihandlers.RequireAuth)
	e.POST("/dashboard/applications/:applicationId/api-keys", uiHandler.CreateAPIKey, uihandlers.RequireAuth)
	e.POST("/dashboard/applications/:applicationId/api-keys/:keyId/revoke", uiHandler.RevokeAPIKey, uihandlers.RequireAuth)

	v1Group := e.Group("/api/v1")
	v1Group.GET("/health", HealthHandler)
	v1Group.POST("/browsers/live/sessions", liveHandler.CreateSession, apiKeyMiddleware)
	v1Group.GET("/browsers/live", liveHandler.ShowPage)
	v1Group.GET("/browsers/live/state", liveHandler.State)
	v1Group.GET("/browsers/live/frame", liveHandler.Frame)
	v1Group.POST("/browsers/live/input", liveHandler.Input)
	v1Group.POST("/browsers/live/submit", liveHandler.Submit)
	v1Group.POST("/browsers/live/replay", liveHandler.Replay)
	v1Group.POST("/browsers/live/decision", liveHandler.Decide)

	browsersGroup := v1Group.Group("/browsers", apiKeyMiddleware)
	browsersGroup.POST("", browsersHandler.SpawnBrowser)
	browsersGroup.GET("", browsersHandler.ListBrowsers)
	browsersGroup.GET("/:id", browsersHandler.GetBrowser)
	browsersGroup.POST("/:id/keepalive", browsersHandler.KeepAliveBrowser)
	browsersGroup.DELETE("/:id", browsersHandler.CloseBrowser)
	browsersGroup.POST("/:id/recordings", browsersHandler.StartRecording)
	browsersGroup.POST("/:id/recordings/:rid/stop", browsersHandler.StopRecording)
	browsersGroup.GET("/:id/recordings", browsersHandler.ListRecordings)
	browsersGroup.GET("/:id/recordings/:rid/export", browsersHandler.ExportRecording)

	recordingsGroup := v1Group.Group("/recordings", apiKeyMiddleware)
	recordingsGroup.GET("/:rid", browsersHandler.GetRecordingByID)
	recordingsGroup.GET("/:rid/export", browsersHandler.ExportRecordingByID)
	recordingsGroup.POST("/:rid/replay", browsersHandler.ReplayRecordingByID)
}
