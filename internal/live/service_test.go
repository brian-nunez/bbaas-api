package live

import "testing"

func TestBuildLiveURL(t *testing.T) {
	t.Parallel()

	session := Session{
		SessionID:   "lvs_123",
		BrowserID:   "brw_123",
		RedirectURL: "https://app.example.com/api/ingest",
	}

	liveURL, err := BuildLiveURL("https://api.example.com", session)
	if err != nil {
		t.Fatalf("build live url: %v", err)
	}

	expected := "https://api.example.com/api/v1/browsers/live?browserId=brw_123&redirect=https%3A%2F%2Fapp.example.com%2Fapi%2Fingest&sessionId=lvs_123"
	if liveURL != expected {
		t.Fatalf("unexpected live url\nexpected: %s\nactual:   %s", expected, liveURL)
	}
}

func TestBuildRedirectURL(t *testing.T) {
	t.Parallel()

	redirectURL, err := buildRedirectURL("https://app.example.com/api/ingest?from=bbaas", "lvs_1", "rec_1", "accepted")
	if err != nil {
		t.Fatalf("build redirect url: %v", err)
	}

	expected := "https://app.example.com/api/ingest?from=bbaas&recordingId=rec_1&sessionId=lvs_1&status=accepted"
	if redirectURL != expected {
		t.Fatalf("unexpected redirect url\nexpected: %s\nactual:   %s", expected, redirectURL)
	}
}

func TestNormalizeAbsoluteURL(t *testing.T) {
	t.Parallel()

	if _, err := normalizeAbsoluteURL("/relative/path"); err == nil {
		t.Fatalf("expected relative URL to fail")
	}

	if _, err := normalizeAbsoluteURL("ftp://example.com/path"); err == nil {
		t.Fatalf("expected non-http URL to fail")
	}

	normalized, err := normalizeAbsoluteURL("https://example.com/path")
	if err != nil {
		t.Fatalf("normalize absolute url: %v", err)
	}
	if normalized != "https://example.com/path" {
		t.Fatalf("unexpected normalized URL: %s", normalized)
	}
}
