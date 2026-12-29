// Package library stores what the desktop app knows about each photo folder.
//
// Marks refer to photos by their path inside the folder, so every folder has its
// own database and thumbnails:
//
//	~/Library/Application Support/foto-ill/
//	    config.json
//	    libraries/<id>/marks.db
//	    libraries/<id>/thumbs/
package library

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"fotoill-api-2/api"
)

type Config struct {
	PhotoDir string `json:"photoDir"` // the folder that was open last
}

// Root is the app's data folder.
func Root() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "foto-ill"), nil
}

func LoadConfig() (Config, error) {
	var cfg Config
	root, err := Root()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(filepath.Join(root, "config.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	return cfg, json.Unmarshal(data, &cfg)
}

func SaveConfig(cfg Config) error {
	root, err := Root()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "config.json"), data, 0644)
}

// DataDir returns the data folder of a photo folder, creating it if needed.
func DataDir(photoDir string) (string, error) {
	root, err := Root()
	if err != nil {
		return "", err
	}
	id := sha256.Sum256([]byte(filepath.Clean(photoDir)))
	dir := filepath.Join(root, "libraries", hex.EncodeToString(id[:6]))
	return dir, os.MkdirAll(dir, 0755)
}

func ThumbsDir(dataDir string) string { return filepath.Join(dataDir, "thumbs") }

// OpenDB opens the marks database in dataDir and creates its schema.
func OpenDB(dataDir string) (*gorm.DB, error) {
	dsn := url.URL{
		Scheme:   "file",
		Path:     filepath.ToSlash(filepath.Join(dataDir, "marks.db")),
		RawQuery: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
	}
	db, err := gorm.Open(sqlite.Open(dsn.String()), &gorm.Config{
		// "record not found" is an ordinary result when a photo has no marks yet.
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, err
	}
	if err := db.AutoMigrate(&api.Act{}); err != nil {
		return nil, err
	}
	err = db.Exec("CREATE INDEX IF NOT EXISTS idx_acts_name ON acts(name)").Error
	return db, err
}
