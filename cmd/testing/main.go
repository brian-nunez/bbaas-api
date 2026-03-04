package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/brian-nunez/bbaas-api/sdk/go/bbaas"
	"github.com/playwright-community/playwright-go"
)

func main() {
	ctx := context.Background()

	baseURL := envOrDefault("BBAAS_BASE_URL", "http://127.0.0.1:8080")
	apiKey := mustEnv("BBAAS_API_KEY")

	client, err := bbaas.NewClient(baseURL, bbaas.WithAPIToken(apiKey))
	if err != nil {
		log.Fatalf("create sdk client: %v", err)
	}

	idleTimeoutSeconds := 10 * 60

	// 1) Spawn source browser and record interactions.
	source, err := client.SpawnBrowser(ctx, bbaas.SpawnBrowserRequest{
		IdleTimeoutSeconds: &idleTimeoutSeconds,
	})
	if err != nil {
		log.Fatalf("spawn source browser: %v", err)
	}
	sourceBrowserID := source.Browser.ID
	fmt.Printf("source browser: %s\n", sourceBrowserID)

	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = client.CloseBrowser(closeCtx, sourceBrowserID)
	}()

	pw, err := playwright.Run()
	if err != nil {
		log.Fatalf("start playwright: %v", err)
	}
	defer func() { _ = pw.Stop() }()

	sourcePWBrowser, err := pw.Chromium.ConnectOverCDP(source.Browser.CDPURL)
	if err != nil {
		log.Fatalf("connect source browser over cdp: %v", err)
	}
	defer func() { _ = sourcePWBrowser.Close() }()

	sourcePage, err := sourcePWBrowser.NewPage()
	if err != nil {
		log.Fatalf("create source page: %v", err)
	}

	if err := sourcePage.SetViewportSize(1280, 720); err != nil {
		log.Fatalf("set source viewport: %v", err)
	}

	started, err := client.StartRecording(ctx, sourceBrowserID, bbaas.StartRecordingRequest{RedactionMode: "off"})
	if err != nil {
		log.Fatalf("start recording: %v", err)
	}
	recordingID := started.Recording.ID
	fmt.Printf("recording id: %s\n", recordingID)

	// Recorder CDP instrumentation is async; wait briefly before first action.
	time.Sleep(1200 * time.Millisecond)

	sourcePage.Goto("https://a11y.b8z.me")
	sourcePage.Click("a[href='/login']")

	sourcePage.Fill("[name='email']", "demo@bjnunez.com")
	sourcePage.Fill("[name='password']", "password123")
	sourcePage.Click("[type='submit']")

	time.Sleep(1200 * time.Millisecond)

	sourcePage.Fill("[name='target']", "https://audioscribe.b8z.me")
	time.Sleep(1200 * time.Millisecond)

	sourcePage.Click("form[action='/scans'] [type='submit']")
	time.Sleep(1200 * time.Millisecond)

	time.Sleep(1200 * time.Millisecond)

	stopped, err := client.StopRecording(ctx, sourceBrowserID, recordingID)
	if err != nil {
		log.Fatalf("stop recording: %v", err)
	}

	// 2) Retrieve and export using recording ID only.
	recordingByID, err := client.GetRecording(ctx, recordingID)
	if err != nil {
		log.Fatalf("get recording by id: %v", err)
	}

	exportedByID, err := client.ExportRecordingByID(ctx, recordingID)
	if err != nil {
		log.Fatalf("export recording by id: %v", err)
	}

	// 3) Spawn target browser and replay using recording ID only.
	target, err := client.SpawnBrowser(ctx, bbaas.SpawnBrowserRequest{
		IdleTimeoutSeconds: &idleTimeoutSeconds,
	})
	if err != nil {
		log.Fatalf("spawn target browser: %v", err)
	}
	targetBrowserID := target.Browser.ID
	fmt.Printf("target browser: %s\n", targetBrowserID)

	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = client.CloseBrowser(closeCtx, targetBrowserID)
	}()

	replayCtx, cancelReplay := context.WithTimeout(ctx, 15*time.Minute)
	defer cancelReplay()

	replayed, err := client.ReplayRecording(replayCtx, recordingID, bbaas.ReplayRecordingRequest{
		BrowserID:      targetBrowserID,
		ActionDelayMS:  120,
		TimeoutSeconds: 600,
	})
	if err != nil {
		log.Fatalf("replay recording by id: %v", err)
	}

	summary := map[string]interface{}{
		"recordingId":              recordingID,
		"recordingStatus":          stopped.Recording.Status,
		"recordingBrowserId":       recordingByID.BrowserID,
		"recordedActionCount":      len(exportedByID.Actions),
		"replayTargetBrowserId":    replayed.Replay.BrowserID,
		"replayExecutedActions":    replayed.Replay.ExecutedActions,
		"replayFailedActions":      replayed.Replay.FailedActions,
		"replayErrors":             replayed.Replay.Errors,
		"firstRecordedActionsByID": head(exportedByID.Actions, 5),
	}

	output, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		log.Fatalf("marshal summary: %v", err)
	}

	fmt.Println(string(output))
}

func runLabelFormScenario(page playwright.Page) error {
	html := `<!doctype html>
<html><body>
  <form id="f">
    <label id="email-label" for="email"><span id="email-label-span">Email Address</span></label>
    <input id="email" name="email" type="email" />

    <label id="notes-label" for="notes"><span id="notes-label-span">Notes</span></label>
    <input id="notes" name="notes" type="text" />

    <button id="submit" type="submit">Submit</button>
  </form>
</body></html>`

	if err := page.SetContent(html); err != nil {
		return err
	}
	if err := page.Click("#email-label-span"); err != nil {
		return err
	}
	if err := page.Fill("#email", "alice@example.com"); err != nil {
		return err
	}
	if err := page.Fill("#notes", "hello-from-replay"); err != nil {
		return err
	}
	if err := page.Click("#submit"); err != nil {
		return err
	}

	return nil
}

func runRoleButtonScenario(page playwright.Page) error {
	html := `<!doctype html>
<html><body>
  <div id="save" role="button" tabindex="0" onclick="document.getElementById('status').textContent='saved'">Save Changes</div>
  <p id="status">idle</p>
</body></html>`

	if err := page.SetContent(html); err != nil {
		return err
	}

	return page.Click("#save")
}

func runIframeScenario(page playwright.Page) error {
	html := `<!doctype html>
<html><body>
  <iframe id="demo-frame" srcdoc="
    <!doctype html>
    <html><body>
      <button id='frame-btn'>Inside Frame</button>
    </body></html>
  "></iframe>
</body></html>`

	if err := page.SetContent(html); err != nil {
		return err
	}

	time.Sleep(500 * time.Millisecond)

	for _, frame := range page.Frames() {
		if frame.ParentFrame() == nil {
			continue
		}
		if err := frame.Click("#frame-btn"); err == nil {
			return nil
		}
	}

	return fmt.Errorf("iframe button not found")
}

func head(actions []map[string]interface{}, n int) []map[string]interface{} {
	if n <= 0 || len(actions) == 0 {
		return []map[string]interface{}{}
	}
	if len(actions) <= n {
		return actions
	}
	return actions[:n]
}

func envOrDefault(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func mustEnv(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("missing required env var: %s", key)
	}
	return value
}
