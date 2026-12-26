package httpapi

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestEmbeddedSetup(t *testing.T) {
	s := &Server{}
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.spa(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || w.Body.Len() == 0 {
			t.Fatalf("%s: status %d, %d bytes", path, w.Code, w.Body.Len())
		}
		return w
	}
	html := get("/setup").Body.String()
	assets := regexp.MustCompile(`(?:src|href)="(/assets/[^"]+)"`).FindAllStringSubmatch(html, -1)
	js, css := false, false
	for _, match := range assets {
		path := match[1]
		if strings.HasPrefix(get(path).Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s served the SPA fallback", path)
		}
		js = js || strings.HasSuffix(path, ".js")
		css = css || strings.HasSuffix(path, ".css")
	}
	if !js || !css {
		t.Fatal("setup page needs the built JavaScript and stylesheet")
	}
}
