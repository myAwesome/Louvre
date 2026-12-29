package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"gorm.io/gorm"

	"foto-ill-desktop/library"
	"fotoill-api-2/api"
)

// App answers every request of the window: API calls, photos and the frontend.
// Nothing listens on a network port.
type App struct {
	ctx      context.Context
	frontend fs.FS

	mu       sync.RWMutex
	photos   http.Handler // nil until a photo folder is open
	db       *gorm.DB
	photoDir string
	problem  string // shown on the welcome page
}

func NewApp(frontend fs.FS) *App {
	app := &App{frontend: frontend}
	cfg, err := library.LoadConfig()
	if err == nil && cfg.PhotoDir != "" {
		err = app.openLibrary(cfg.PhotoDir)
	}
	if err != nil {
		app.problem = err.Error()
	}
	return app
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) openLibrary(photoDir string) error {
	if info, err := os.Stat(photoDir); err != nil {
		return fmt.Errorf("cannot open the photo folder: %w", err)
	} else if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", photoDir)
	}
	dataDir, err := library.DataDir(photoDir)
	if err != nil {
		return err
	}
	db, err := library.OpenDB(dataDir)
	if err != nil {
		return fmt.Errorf("cannot open the marks database: %w", err)
	}
	server, err := api.New(api.Config{DB: db, Dir: photoDir, ThumbsDir: library.ThumbsDir(dataDir)})
	if err != nil {
		return err
	}
	r := gin.New()
	r.Use(gin.Recovery())
	server.Register(r.Group("/api"))
	server.RegisterAssets(r)

	a.mu.Lock()
	oldDB := a.db
	a.photos, a.db, a.photoDir, a.problem = r, db, photoDir, ""
	a.mu.Unlock()
	if oldDB != nil {
		if conn, err := oldDB.DB(); err == nil {
			conn.Close()
		}
	}
	return library.SaveConfig(library.Config{PhotoDir: photoDir})
}

// chooseLibrary asks for a folder and opens it. Cancelling changes nothing.
func (a *App) chooseLibrary() {
	a.mu.RLock()
	current := a.photoDir
	a.mu.RUnlock()

	photoDir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Choose a photo folder",
		DefaultDirectory: current,
	})
	if err == nil && photoDir == "" {
		return
	}
	if err == nil {
		err = a.openLibrary(photoDir)
	}
	if err != nil {
		_, _ = runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
			Type:    runtime.ErrorDialog,
			Title:   "Cannot open the folder",
			Message: err.Error(),
		})
		return
	}
	runtime.WindowSetTitle(a.ctx, windowTitle(photoDir))
	runtime.WindowReloadApp(a.ctx)
}

func windowTitle(photoDir string) string {
	if photoDir == "" {
		return "foto-ill"
	}
	return "foto-ill — " + path.Base(photoDir)
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/open-library" && r.Method == http.MethodPost {
		go a.chooseLibrary()
		w.WriteHeader(http.StatusAccepted)
		return
	}

	a.mu.RLock()
	photos, problem := a.photos, a.problem
	a.mu.RUnlock()

	isData := strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/assets/")
	switch {
	case photos != nil && isData:
		photos.ServeHTTP(w, r)
	case isData:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "no photo folder is open"})
	case photos == nil:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = welcomePage.Execute(w, problem)
	default:
		a.serveFrontend(w, r)
	}
}

// serveFrontend falls back to index.html, as the routes live in the browser.
func (a *App) serveFrontend(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if info, err := fs.Stat(a.frontend, name); err != nil || info.IsDir() {
		index, err := fs.ReadFile(a.frontend, "index.html")
		if err != nil {
			http.Error(w, "the frontend is not built", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(index)
		return
	}
	http.ServeFileFS(w, r, a.frontend, name)
}

var welcomePage = template.Must(template.New("welcome").Parse(`<!DOCTYPE html>
<html lang="uk">
<head>
<meta charset="utf-8">
<title>foto-ill</title>
<style>
  :root { color-scheme: light dark; }
  body { font: 15px -apple-system, sans-serif; height: 100vh; margin: 0;
         display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 14px; }
  h1 { font-size: 22px; margin: 0; }
  p { margin: 0; opacity: .7; }
  .problem { color: #d33; opacity: 1; max-width: 70vw; text-align: center; }
  button { font: inherit; padding: 9px 18px; border: 0; border-radius: 7px; background: #2563eb; color: #fff; }
</style>
</head>
<body>
  <h1>Виберіть теку з фото</h1>
  <p>Самі фото лишаться на місці.</p>
  {{if .}}<p class="problem">{{.}}</p>{{end}}
  <button onclick="fetch('/api/open-library', {method: 'POST'})">Вибрати теку…</button>
</body>
</html>`))
