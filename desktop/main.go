package main

import (
	"embed"
	"io/fs"
	"log"
	goruntime "runtime"

	"github.com/gin-gonic/gin"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var dist embed.FS

func main() {
	gin.SetMode(gin.ReleaseMode)

	frontend, err := fs.Sub(dist, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	app := NewApp(frontend)

	appMenu := menu.NewMenu()
	if goruntime.GOOS == "darwin" {
		appMenu.Append(menu.AppMenu())
	}
	file := appMenu.AddSubmenu("File")
	file.AddText("Open Photo Folder…", keys.CmdOrCtrl("o"), func(*menu.CallbackData) { go app.chooseLibrary() })
	file.AddText("Reload", keys.CmdOrCtrl("r"), func(*menu.CallbackData) { runtime.WindowReload(app.ctx) })
	if goruntime.GOOS == "darwin" {
		appMenu.Append(menu.EditMenu())
		appMenu.Append(menu.WindowMenu())
	}

	err = wails.Run(&options.App{
		Title:       windowTitle(app.photoDir),
		Width:       1320,
		Height:      900,
		MinWidth:    760,
		MinHeight:   500,
		Menu:        appMenu,
		OnStartup:   app.startup,
		AssetServer: &assetserver.Options{Handler: app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
