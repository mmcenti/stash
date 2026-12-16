package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestTrackerDeepLinksServeClientApp(t *testing.T) {
	frontend := FromFS(fstest.MapFS{
		"assets/200.html": {Data: []byte("<html><head></head><body>Stash app</body></html>")},
	})
	for _, path := range []string{"/tracker", "/tracker/join/example-token"} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			frontend.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Stash app") ||
				response.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
				t.Fatalf("tracker deep link did not serve the private app shell: %d %s", response.Code, response.Body.String())
			}
		})
	}
}
