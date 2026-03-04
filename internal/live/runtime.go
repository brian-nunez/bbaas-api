package live

import (
	"fmt"
	"strings"
	"sync"

	"github.com/playwright-community/playwright-go"
)

const (
	defaultViewportWidth  = 1280
	defaultViewportHeight = 720
)

type runtimeManager struct {
	mu       sync.Mutex
	sessions map[string]*runtimeSession
	pwOnce   sync.Once
	pw       *playwright.Playwright
	pwErr    error
}

type runtimeSession struct {
	mu          sync.Mutex
	cdpURL      string
	browser     playwright.Browser
	page        playwright.Page
	initialized bool
}

func newRuntimeManager() *runtimeManager {
	return &runtimeManager{
		sessions: make(map[string]*runtimeSession),
	}
}

func (r *runtimeManager) captureFrame(sessionID string, cdpURL string, startURL string) ([]byte, error) {
	session, err := r.ensureSession(sessionID, cdpURL, startURL)
	if err != nil {
		return nil, err
	}

	session.mu.Lock()
	defer session.mu.Unlock()

	return session.page.Screenshot(playwright.PageScreenshotOptions{
		Type:    playwright.ScreenshotTypeJpeg,
		Quality: playwright.Int(72),
	})
}

func (r *runtimeManager) sendInput(sessionID string, cdpURL string, startURL string, request InputRequest) error {
	session, err := r.ensureSession(sessionID, cdpURL, startURL)
	if err != nil {
		return err
	}

	session.mu.Lock()
	defer session.mu.Unlock()

	eventType := strings.ToLower(strings.TrimSpace(request.Type))
	switch eventType {
	case "click":
		clickCount := request.ClickCount
		if clickCount <= 0 {
			clickCount = 1
		}
		return session.page.Mouse().Click(request.X, request.Y, playwright.MouseClickOptions{
			Button:     normalizeMouseButton(request.Button),
			ClickCount: playwright.Int(clickCount),
		})
	case "dblclick":
		return session.page.Mouse().Dblclick(request.X, request.Y, playwright.MouseDblclickOptions{
			Button: normalizeMouseButton(request.Button),
		})
	case "wheel", "scroll":
		return session.page.Mouse().Wheel(request.DeltaX, request.DeltaY)
	case "keydown":
		if strings.TrimSpace(request.Key) == "" {
			return fmt.Errorf("key is required for keydown")
		}
		return session.page.Keyboard().Down(request.Key)
	case "keyup":
		if strings.TrimSpace(request.Key) == "" {
			return fmt.Errorf("key is required for keyup")
		}
		return session.page.Keyboard().Up(request.Key)
	case "type":
		if request.Text == "" {
			return nil
		}
		return session.page.Keyboard().Type(request.Text)
	case "press":
		if strings.TrimSpace(request.Key) == "" {
			return fmt.Errorf("key is required for press")
		}
		return session.page.Keyboard().Press(request.Key)
	case "navigate":
		if strings.TrimSpace(request.URL) == "" {
			return fmt.Errorf("url is required for navigate")
		}
		_, err := session.page.Goto(request.URL, playwright.PageGotoOptions{
			WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		})
		return err
	default:
		return fmt.Errorf("unsupported input type %q", request.Type)
	}
}

func (r *runtimeManager) close(sessionID string) {
	r.mu.Lock()
	session, found := r.sessions[sessionID]
	if found {
		delete(r.sessions, sessionID)
	}
	r.mu.Unlock()
	if !found {
		return
	}

	session.mu.Lock()
	defer session.mu.Unlock()
	if session.browser != nil {
		_ = session.browser.Close()
	}
}

func (r *runtimeManager) ensureSession(sessionID string, cdpURL string, startURL string) (*runtimeSession, error) {
	trimmedCDPURL := strings.TrimSpace(cdpURL)
	if trimmedCDPURL == "" {
		return nil, fmt.Errorf("missing cdp url")
	}

	r.mu.Lock()
	session, found := r.sessions[sessionID]
	if !found {
		session = &runtimeSession{cdpURL: trimmedCDPURL}
		r.sessions[sessionID] = session
	}
	r.mu.Unlock()

	session.mu.Lock()
	defer session.mu.Unlock()

	if session.cdpURL == "" {
		session.cdpURL = trimmedCDPURL
	}

	if session.browser == nil {
		pw, err := r.getPlaywright()
		if err != nil {
			return nil, err
		}

		browser, err := pw.Chromium.ConnectOverCDP(session.cdpURL)
		if err != nil {
			return nil, fmt.Errorf("connect live runtime browser over cdp: %w", err)
		}
		session.browser = browser
	}

	if session.page == nil {
		page, err := ensureLivePage(session.browser)
		if err != nil {
			return nil, err
		}
		session.page = page
	}

	if !session.initialized {
		if err := session.page.SetViewportSize(defaultViewportWidth, defaultViewportHeight); err != nil {
			return nil, fmt.Errorf("set live runtime viewport: %w", err)
		}

		if trimmedStartURL := strings.TrimSpace(startURL); trimmedStartURL != "" {
			if _, err := session.page.Goto(trimmedStartURL, playwright.PageGotoOptions{
				WaitUntil: playwright.WaitUntilStateDomcontentloaded,
				Timeout:   playwright.Float(45000),
			}); err != nil {
				// Keep the live session usable even when start URL navigation fails.
				// The user can still navigate manually from the live viewport.
			}
		}

		session.initialized = true
	}

	return session, nil
}

func (r *runtimeManager) getPlaywright() (*playwright.Playwright, error) {
	r.pwOnce.Do(func() {
		r.pw, r.pwErr = playwright.Run()
	})
	if r.pwErr != nil {
		return nil, fmt.Errorf("start playwright runtime: %w", r.pwErr)
	}

	return r.pw, nil
}

func ensureLivePage(browser playwright.Browser) (playwright.Page, error) {
	contexts := browser.Contexts()
	for _, browserContext := range contexts {
		pages := browserContext.Pages()
		if len(pages) > 0 {
			return pages[0], nil
		}
	}

	browserContext, err := browser.NewContext()
	if err != nil {
		return nil, fmt.Errorf("create live runtime browser context: %w", err)
	}

	page, err := browserContext.NewPage()
	if err != nil {
		return nil, fmt.Errorf("create live runtime page: %w", err)
	}

	return page, nil
}

func normalizeMouseButton(button string) *playwright.MouseButton {
	switch strings.ToLower(strings.TrimSpace(button)) {
	case "middle":
		return playwright.MouseButtonMiddle
	case "right":
		return playwright.MouseButtonRight
	default:
		return playwright.MouseButtonLeft
	}
}
