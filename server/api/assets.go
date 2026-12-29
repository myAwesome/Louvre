package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// thumbSlots limits how many thumbnails are rendered at once: each one holds a
// fully decoded photo in memory.
var thumbSlots = make(chan struct{}, 4)

// RegisterAssets serves photos and thumbnails at the paths the frontend uses.
// The web version does not need it, as its dev server serves public/assets.
func (s *Server) RegisterAssets(r gin.IRoutes) {
	r.GET("/assets/origin/*name", func(c *gin.Context) {
		s.serveAsset(c, s.dir, false)
	})
	r.GET("/assets/300/*name", func(c *gin.Context) {
		s.serveAsset(c, s.thumbsDir, true)
	})
}

func (s *Server) serveAsset(c *gin.Context, root string, isThumb bool) {
	original, err := s.validateItemPath(c.Param("name"))
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	relPath, err := filepath.Rel(s.dir, original)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	path := filepath.Join(root, relPath)

	if isThumb {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			switch strings.ToLower(filepath.Ext(original)) {
			case ".jpg", ".jpeg", ".png":
				thumbSlots <- struct{}{}
				err := createThumbnail(original, path, thumbSize)
				<-thumbSlots
				if err != nil {
					c.Status(http.StatusNotFound)
					return
				}
			}
		}
	}

	f, err := os.Open(path)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "no-cache")
	http.ServeContent(c.Writer, c.Request, info.Name(), info.ModTime(), f)
}
