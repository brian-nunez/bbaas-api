package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/brian-nunez/bbaas-api/sdk/go/bbaas"
)

func main() {
	ctx := context.Background()

	baseURL := envOrDefault("BBAAS_BASE_URL", "http://127.0.0.1:8080")
	apiKey := mustEnv("BBAAS_API_KEY")
	startURL := envOrDefault("BBAAS_LIVE_START_URL", "https://a11y.b8z.me")
	redirectURL := envOrDefault("BBAAS_LIVE_REDIRECT_URL", "https://example.com/api/ingest")
	idleTimeoutSeconds := envIntOrDefault("BBAAS_LIVE_IDLE_TIMEOUT_SECONDS", 600)

	client, err := bbaas.NewClient(baseURL, bbaas.WithAPIToken(apiKey))
	if err != nil {
		log.Fatalf("create sdk client: %v", err)
	}

	spawned, err := client.SpawnBrowser(ctx, bbaas.SpawnBrowserRequest{
		IdleTimeoutSeconds: &idleTimeoutSeconds,
	})
	if err != nil {
		log.Fatalf("spawn browser: %v", err)
	}

	liveSession, err := client.CreateLiveSession(ctx, bbaas.CreateLiveSessionRequest{
		BrowserID:   spawned.Browser.ID,
		StartURL:    startURL,
		RedirectURL: redirectURL,
		// Default recording safety policy for live sessions.
		RedactionMode: "maskInputs",
	})
	if err != nil {
		log.Fatalf("create live session: %v", err)
	}

	summary := map[string]any{
		"baseURL":         baseURL,
		"browserId":       spawned.Browser.ID,
		"sessionId":       liveSession.LiveSession.SessionID,
		"recordingStatus": liveSession.LiveSession.Status,
		"startUrl":        liveSession.LiveSession.StartURL,
		"redirectUrl":     liveSession.LiveSession.RedirectURL,
		"liveUrl":         liveSession.LiveURL,
		"decisionAt":      liveSession.LiveSession.DecisionAt,
		"expiresAt":       liveSession.LiveSession.ExpiresAt,
	}

	output, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		log.Fatalf("marshal summary: %v", err)
	}

	fmt.Println(string(output))
	fmt.Println()
	fmt.Println("Next steps:")
	fmt.Printf("1) Send your end user to: %s\n", liveSession.LiveURL)
	fmt.Println("2) Recording auto-starts when they land on that page")
	fmt.Println("3) User submits, optionally replays, then accepts/declines")
	fmt.Println("4) They are redirected with query params: sessionId, recordingId, status")
	fmt.Println()
	fmt.Println("Public state endpoint (optional debug):")
	fmt.Printf("curl -s '%s/api/v1/browsers/live/state?sessionId=%s' | jq\n", strings.TrimRight(baseURL, "/"), liveSession.LiveSession.SessionID)
	fmt.Println()
	fmt.Printf("Generated at: %s\n", time.Now().UTC().Format(time.RFC3339))
}

func envOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func envIntOrDefault(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func mustEnv(key string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		log.Fatalf("missing required env var: %s", key)
	}
	return value
}
