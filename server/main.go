package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"fotoill-api-2/api"
)

func openDB() *gorm.DB {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		log.Fatal("DB_DSN environment variable is required")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("Cannot connect to DB:", err)
	}
	if err := ensureActsDataColumn(db); err != nil {
		log.Fatal("Cannot migrate DB schema:", err)
	}
	return db
}

func ensureActsDataColumn(db *gorm.DB) error {
	var count int64
	check := db.Raw(`
		SELECT COUNT(*)
		FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE()
		  AND TABLE_NAME = 'acts'
		  AND COLUMN_NAME = 'data'
	`).Scan(&count)
	if check.Error != nil {
		return check.Error
	}

	if count > 0 {
		return nil
	}

	return db.Exec("ALTER TABLE `acts` ADD COLUMN `data` LONGTEXT NULL").Error
}

func authMiddleware(apiKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if apiKey != "" && c.GetHeader("X-API-Key") != apiKey {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Next()
	}
}

func main() {
	// Load .env if present (ignored if file doesn't exist)
	_ = godotenv.Load()

	dir := os.Getenv("ASSETS_DIR")
	if dir == "" {
		log.Fatal("ASSETS_DIR environment variable is required")
	}
	thumbsDir := os.Getenv("THUMBS_DIR")
	if thumbsDir == "" {
		thumbsDir = filepath.Join(filepath.Dir(dir), "300")
	}
	apiKey := os.Getenv("API_KEY")
	if apiKey == "" {
		log.Println("WARNING: API_KEY not set, authentication is disabled")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	photos, err := api.New(api.Config{
		DB:           openDB(),
		Dir:          dir,
		ThumbsDir:    thumbsDir,
		PhotoshopApp: os.Getenv("PHOTOSHOP_APP"),
	})
	if err != nil {
		log.Fatal(err)
	}

	r := gin.Default()

	corsOrigins := os.Getenv("CORS_ALLOWED_ORIGINS")
	if corsOrigins == "" {
		corsOrigins = "http://localhost:3000"
	}

	// Налаштування CORS
	r.Use(cors.New(cors.Config{
		AllowOrigins:     strings.Split(corsOrigins, ","),
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "X-API-Key"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	r.Use(authMiddleware(apiKey))

	photos.Register(r)

	r.Run(":" + port)
}
