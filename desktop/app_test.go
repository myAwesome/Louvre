package main

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
)

func request(t *testing.T, app *App, method, url, body string) (int, string) {
	t.Helper()
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	if body != "" {
		r.ContentLength = -1 // Wails does not know the length
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	data, _ := io.ReadAll(w.Result().Body)
	return w.Code, string(data)
}

func TestApp(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	frontend := fstest.MapFS{
		"index.html":       {Data: []byte("INDEX")},
		"static/js/app.js": {Data: []byte("SCRIPT")},
	}

	app := NewApp(frontend)
	if _, body := request(t, app, "GET", "/", ""); !strings.Contains(body, "/api/open-library") {
		t.Fatalf("expected the welcome page, got %q", body)
	}
	if code, _ := request(t, app, "GET", "/api/scan", ""); code != 409 {
		t.Fatalf("scan without a folder: %d", code)
	}

	first, second := t.TempDir(), t.TempDir()
	for _, dir := range []string{first, second} {
		os.WriteFile(filepath.Join(dir, "a.jpg"), []byte("photo"), 0644)
	}
	if err := app.openLibrary(first); err != nil {
		t.Fatal(err)
	}
	for url, want := range map[string]string{
		"/": "INDEX", "/bin": "INDEX", "/folders/2026%2Fx": "INDEX",
		"/static/js/app.js":    "SCRIPT",
		"/assets/origin/a.jpg": "photo",
	} {
		if _, body := request(t, app, "GET", url, ""); body != want {
			t.Errorf("%s = %q, want %q", url, body, want)
		}
	}

	if code, body := request(t, app, "POST", "/api/actions?name=a.jpg&action=book", ""); code != 201 {
		t.Fatalf("mark: %d %s", code, body)
	}
	if _, body := request(t, app, "POST", "/api/actions", `{"name":"a.jpg","data":{"crop":true}}`); !strings.Contains(body, `"crop":true`) {
		t.Fatalf("data patch ignored: %s", body)
	}

	// Another folder has its own marks, and the first one keeps them.
	if err := app.openLibrary(second); err != nil {
		t.Fatal(err)
	}
	if _, body := request(t, app, "GET", "/api/all-book", ""); body != "[]" {
		t.Fatalf("marks leaked between folders: %s", body)
	}
	if err := app.openLibrary(first); err != nil {
		t.Fatal(err)
	}
	if _, body := request(t, NewApp(frontend), "GET", "/api/all-book", ""); !strings.Contains(body, `"crop":true`) {
		t.Fatalf("marks were not kept after a restart: %s", body)
	}
}

func TestMissingFolder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	dir := filepath.Join(t.TempDir(), "photos")
	os.Mkdir(dir, 0755)
	if err := NewApp(nil).openLibrary(dir); err != nil {
		t.Fatal(err)
	}
	os.Remove(dir)
	if _, body := request(t, NewApp(nil), "GET", "/", ""); !strings.Contains(body, "cannot open the photo folder") {
		t.Fatalf("the problem is not shown: %s", body)
	}
}
