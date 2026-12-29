// Command import-marks copies the marks of the web version from MySQL into the
// desktop app and opens the same photo folder there. MySQL is only read.
//
// Run it from the desktop folder while the app is closed:
//
//	go run ./cmd/import-marks
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"foto-ill-desktop/library"
	"fotoill-api-2/api"
)

func main() {
	envPath := flag.String("env", "../server/.env", "settings of the web version")
	replace := flag.Bool("replace", false, "replace marks that are already in the desktop app")
	flag.Parse()
	if err := run(*envPath, *replace); err != nil {
		log.Fatal(err)
	}
}

func run(envPath string, replace bool) error {
	env, err := godotenv.Read(envPath)
	if err != nil {
		return err
	}
	if env["DB_DSN"] == "" || env["ASSETS_DIR"] == "" {
		return fmt.Errorf("DB_DSN and ASSETS_DIR must be set in %s", envPath)
	}
	photoDir, err := filepath.Abs(env["ASSETS_DIR"])
	if err != nil {
		return err
	}
	if _, err := os.Stat(photoDir); err != nil {
		return err
	}

	source, err := gorm.Open(mysql.Open(env["DB_DSN"]), &gorm.Config{})
	if err != nil {
		return err
	}
	var acts []api.Act
	if err := source.Order("id").Find(&acts).Error; err != nil {
		return err
	}

	dataDir, err := library.DataDir(photoDir)
	if err != nil {
		return err
	}
	target, err := library.OpenDB(dataDir)
	if err != nil {
		return err
	}
	err = target.Transaction(func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Model(&api.Act{}).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 && !replace {
			return fmt.Errorf("the desktop app already has %d marks; use -replace to overwrite them", existing)
		}
		if err := tx.Where("1 = 1").Delete(&api.Act{}).Error; err != nil {
			return err
		}
		if len(acts) == 0 {
			return nil
		}
		return tx.CreateInBatches(acts, 200).Error
	})
	if err != nil {
		return err
	}

	// Reuse the thumbnails of the web version instead of rendering them again.
	thumbs := library.ThumbsDir(dataDir)
	if existing := env["THUMBS_DIR"]; existing != "" {
		if _, err := os.Lstat(thumbs); os.IsNotExist(err) {
			if existing, err = filepath.Abs(existing); err != nil {
				return err
			}
			if err := os.Symlink(existing, thumbs); err != nil {
				return err
			}
		}
	}

	if err := library.SaveConfig(library.Config{PhotoDir: photoDir}); err != nil {
		return err
	}
	fmt.Printf("Copied %d marks for %s\n", len(acts), photoDir)
	return nil
}
