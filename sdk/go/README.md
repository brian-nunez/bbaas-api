# BBAAS Go SDK

Lightweight API client for the BBAAS API. This SDK wraps HTTP endpoints only and does not include Playwright dependencies.

## Install

This SDK currently lives in the same repository/module:

```go
import "github.com/brian-nunez/bbaas-api/sdk/go/bbaas"
```

## Usage

```go
ctx := context.Background()

client, err := bbaas.NewClient("http://localhost:8080")
if err != nil {
    panic(err)
}

client.SetAPIToken("bka_...generated_from_dashboard...")

spawned, err := client.SpawnBrowser(ctx, bbaas.SpawnBrowserRequest{})
if err != nil {
    panic(err)
}

fmt.Println(spawned.Browser.CDPURL)

started, err := client.StartRecording(ctx, spawned.Browser.ID, bbaas.StartRecordingRequest{
    RedactionMode: "maskInputs",
})
if err != nil {
    panic(err)
}

fmt.Println(started.Recording.ID)

recording, err := client.GetRecording(ctx, started.Recording.ID)
if err != nil {
    panic(err)
}

replayed, err := client.ReplayRecording(ctx, recording.ID, bbaas.ReplayRecordingRequest{
    BrowserID: spawned.Browser.ID,
})
if err != nil {
    panic(err)
}

fmt.Println(replayed.Replay.ExecutedActions)

live, err := client.CreateLiveSession(ctx, bbaas.CreateLiveSessionRequest{
    BrowserID:   spawned.Browser.ID,
    StartURL:    "https://a11y.b8z.me",
    RedirectURL: "https://app.example.com/api/ingest",
})
if err != nil {
    panic(err)
}

fmt.Println(live.LiveURL)
```

## Methods

- `SpawnBrowser`
- `ListBrowsers`
- `GetBrowser`
- `KeepAliveBrowser`
- `CloseBrowser`
- `StartRecording`
- `StopRecording`
- `ListRecordings`
- `ExportRecording`
- `GetRecording`
- `ExportRecordingByID`
- `ReplayRecording`
- `CreateLiveSession`

## Auth

Use `SetAPIToken` or `WithAPIToken(...)` during client construction.
