package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gorm.io/datatypes"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type Act struct {
	ID      uint           `json:"id" gorm:"primaryKey"`
	Name    string         `json:"name"`
	Type    string         `json:"type"`
	Folder  string         `json:"folder"`
	Comment string         `json:"comment"`
	Like    *int8          `json:"like"`
	Delete  *int8          `json:"delete"`
	GP      *int8          `json:"gp"`
	Nomad   *int8          `json:"nomad"`
	Book    *int8          `json:"book"`
	Rank    *int           `json:"rank"`
	Data    datatypes.JSON `json:"data" gorm:"type:longtext"`
}

type ActionRequest struct {
	Name   string                 `json:"name"`
	Action string                 `json:"action"`
	Data   map[string]interface{} `json:"data"`
}

var db *gorm.DB
var dir string
var thumbsDir string
var apiKey string
var photoshopApp string
var port string

func initConfig() {
	// Load .env if present (ignored if file doesn't exist)
	_ = godotenv.Load()

	dir = os.Getenv("ASSETS_DIR")
	if dir == "" {
		log.Fatal("ASSETS_DIR environment variable is required")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		log.Fatalf("Invalid ASSETS_DIR: %v", err)
	}
	dir = absDir

	thumbsDir = os.Getenv("THUMBS_DIR")
	if thumbsDir == "" {
		thumbsDir = filepath.Join(filepath.Dir(dir), "300")
	}
	absThumbsDir, err := filepath.Abs(thumbsDir)
	if err != nil {
		log.Fatalf("Invalid THUMBS_DIR: %v", err)
	}
	thumbsDir = absThumbsDir

	apiKey = os.Getenv("API_KEY")
	if apiKey == "" {
		log.Println("WARNING: API_KEY not set, authentication is disabled")
	}

	photoshopApp = os.Getenv("PHOTOSHOP_APP")
	if photoshopApp == "" {
		photoshopApp = "Adobe Photoshop 2025"
	}

	port = os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
}

func initDB() {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		log.Fatal("DB_DSN environment variable is required")
	}
	var err error
	db, err = gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("Cannot connect to DB:", err)
	}
	if err := ensureActsDataColumn(); err != nil {
		log.Fatal("Cannot migrate DB schema:", err)
	}
}

func ensureActsDataColumn() error {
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

// FileInfo - структура для JSON-відповіді
type FileInfo struct {
	Name      string `json:"name"`
	IsDir     bool   `json:"isDir"`
	FileCount *int   `json:"fileCount,omitempty"` // Nil, якщо це файл
	GP        int64  `json:"gp,omitempty"`
	Nomad     int64  `json:"nomad,omitempty"`
	Like      int64  `json:"like,omitempty"`
	Book      int64  `json:"book,omitempty"`
}

func authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if apiKey != "" && c.GetHeader("X-API-Key") != apiKey {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Next()
	}
}

// validateItemPath validates a user-provided name and returns the safe absolute path
func validateItemPath(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("empty name")
	}
	absPath, err := filepath.Abs(filepath.Join(dir, name))
	if err != nil {
		return "", fmt.Errorf("invalid path")
	}
	rel, err := filepath.Rel(dir, absPath)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("path traversal detected")
	}
	return absPath, nil
}

func openItem(c *gin.Context) {
	name := c.Query("name")
	safePath, err := validateItemPath(name)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid path"})
		return
	}
	cmd := exec.Command("open", safePath)
	cmd.Start()
	c.JSON(http.StatusOK, "ok")
}

func photoshop(c *gin.Context) {
	name := c.Query("name")
	safePath, err := validateItemPath(name)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid path"})
		return
	}
	cmd := exec.Command("open", "-a", photoshopApp, safePath)
	cmd.Start()
	c.JSON(http.StatusOK, "ok")
}

func scanFolder(c *gin.Context) {
	path := c.Query("path")
	fullPath, err := filepath.Abs(filepath.Join(dir, path))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid path"})
		return
	}
	rel, relErr := filepath.Rel(dir, fullPath)
	if relErr != nil || strings.HasPrefix(rel, "..") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid path"})
		return
	}

	entries, err := scanFolderNonRecursive(fullPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var files []FileInfo
	for _, entry := range entries {
		if entry.Name() == ".DS_Store" {
			continue
		}

		item := FileInfo{
			Name:  entry.Name(),
			IsDir: entry.IsDir(),
		}

		// Якщо це директорія, підраховуємо файли та статистику
		if entry.IsDir() {
			subDirPath := filepath.Join(fullPath, entry.Name())
			count, _ := countFilesRecursive(subDirPath) // Пропускаємо помилки для стабільності
			item.FileCount = &count

			// Отримуємо статистику по `gp`, `nomad`, `like` для конкретної директорії
			counts, err := countActions(filepath.Join(path, entry.Name()))
			if err == nil {
				item.GP = counts["gp"]
				item.Nomad = counts["nomad"]
				item.Like = counts["like"]
				item.Book = counts["book"]
			}
		}

		files = append(files, item)
	}

	c.JSON(http.StatusOK, files)
}

func scanFolderNonRecursive(path string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	return entries, nil
}

// Рекурсивний підрахунок файлів у директорії
func countFilesRecursive(path string) (int, error) {
	var count int
	err := filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			count++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

// Функція підрахунку `gp`, `nomad`, `like` для певної директорії
func countActions(path string) (map[string]int64, error) {
	counts := map[string]int64{
		"gp":    0,
		"nomad": 0,
		"like":  0,
		"book":  0,
	}

	// `gp`
	var gpCount int64
	db.Model(&Act{}).Where("name LIKE ? AND gp = 1", path+"%").Count(&gpCount)
	counts["gp"] = gpCount

	// `nomad`
	var nomadCount int64
	db.Model(&Act{}).Where("name LIKE ? AND nomad = 1", path+"%").Count(&nomadCount)
	counts["nomad"] = nomadCount

	// `like`
	var likeCount int64
	db.Model(&Act{}).Where("name LIKE ? AND `like` = 1", path+"%").Count(&likeCount)
	counts["like"] = likeCount

	// `book`
	var bookCount int64
	db.Model(&Act{}).Where("name LIKE ? AND `book` = 1", path+"%").Count(&bookCount)
	counts["book"] = bookCount

	return counts, nil
}

// DuplicateGroup holds files that share the same base name and size.
type DuplicateGroup struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Items []Act  `json:"items"`
}

// findDuplicates matches by name and size rather than by content hash, so copies
// that differ only in same-length metadata (e.g. EXIF orientation) are found too.
func findDuplicates(c *gin.Context) {
	type fileKey struct {
		name string
		size int64
	}
	pathsByKey := map[fileKey][]string{}

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || d.Name() == ".DS_Store" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		relPath, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		key := fileKey{d.Name(), info.Size()}
		pathsByKey[key] = append(pathsByKey[key], relPath)
		return nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var names []string
	for _, paths := range pathsByKey {
		if len(paths) > 1 {
			names = append(names, paths...)
		}
	}

	groups := []DuplicateGroup{}
	if len(names) == 0 {
		c.JSON(http.StatusOK, groups)
		return
	}

	var acts []Act
	if err := db.Where("name IN ?", names).Find(&acts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	actByName := make(map[string]Act, len(acts))
	for _, act := range acts {
		actByName[act.Name] = act
	}

	for key, paths := range pathsByKey {
		if len(paths) < 2 {
			continue
		}
		group := DuplicateGroup{Name: key.name, Size: key.size}
		for _, path := range paths {
			act, ok := actByName[path]
			if !ok {
				act = Act{Name: path}
			}
			group.Items = append(group.Items, act)
		}
		groups = append(groups, group)
	}
	// Order by the first copy's path so that copies from one folder stay together.
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].Items[0].Name < groups[j].Items[0].Name
	})

	c.JSON(http.StatusOK, groups)
}

func trashBin(c *gin.Context) {
	var actions []Act
	result := db.Where("`delete` = 1").Order("rank DESC").Order("id DESC").Find(&actions)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": result.Error.Error()})
		return
	}
	c.JSON(http.StatusOK, actions)
}

// trashScript moves each path to the macOS Trash and prints a JSON array with an
// error message, or an empty string, per path.
const trashScript = `function run(paths) {
	ObjC.import("Foundation");
	return JSON.stringify(paths.map((path) => {
		const error = $();
		const url = $.NSURL.fileURLWithPath(path);
		const ok = $.NSFileManager.defaultManager.trashItemAtURLResultingItemURLError(url, null, error);
		return ok ? "" : ObjC.unwrap(error.localizedDescription) || "unknown error";
	}));
}`

func moveToTrash(paths []string) ([]string, error) {
	args := append([]string{"-l", "JavaScript", "-e", trashScript}, paths...)
	out, err := exec.Command("osascript", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("cannot move files to the Trash: %w", err)
	}
	var messages []string
	if err := json.Unmarshal(out, &messages); err != nil || len(messages) != len(paths) {
		return nil, fmt.Errorf("unexpected response while moving files to the Trash")
	}
	return messages, nil
}

// trashPhotos moves the photos to the Trash with the given function and removes
// their thumbnails. It returns the ids that are gone from disk, including photos
// that were already missing, and the errors for those that are not.
func trashPhotos(acts []Act, move func([]string) ([]string, error)) (gone []uint, errs []string) {
	var pending []Act
	var paths []string
	finish := func(act Act, path string) {
		gone = append(gone, act.ID)
		if relPath, err := filepath.Rel(dir, path); err == nil {
			_ = os.Remove(filepath.Join(thumbsDir, relPath)) // can be generated again
		}
	}

	for _, act := range acts {
		path, err := validateItemPath(act.Name)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", act.Name, err))
			continue
		}
		info, err := os.Lstat(path)
		switch {
		case os.IsNotExist(err):
			finish(act, path)
		case err != nil:
			errs = append(errs, fmt.Sprintf("%s: %v", act.Name, err))
		case info.IsDir():
			errs = append(errs, fmt.Sprintf("%s: is a folder", act.Name))
		default:
			pending = append(pending, act)
			paths = append(paths, path)
		}
	}

	const batchSize = 200 // keeps the command line short
	for start := 0; start < len(paths); start += batchSize {
		end := start + batchSize
		if end > len(paths) {
			end = len(paths)
		}
		messages, err := move(paths[start:end])
		if err != nil {
			errs = append(errs, err.Error())
			break
		}
		for i, message := range messages {
			if message != "" {
				errs = append(errs, fmt.Sprintf("%s: %s", pending[start+i].Name, message))
				continue
			}
			finish(pending[start+i], paths[start+i])
		}
	}
	return gone, errs
}

// emptyTrashBin only touches the requested ids, so photos marked after the user
// confirmed the list are not removed along with it.
func emptyTrashBin(c *gin.Context) {
	var req struct {
		IDs []uint `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ids are required"})
		return
	}

	var actions []Act
	if err := db.Where("`delete` = 1 AND id IN ?", req.IDs).Find(&actions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	gone, errs := trashPhotos(actions, moveToTrash)
	if len(gone) > 0 {
		if err := db.Where("id IN ?", gone).Delete(&Act{}).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"removed": len(gone), "errors": errs})
}

func getActionsByYear(c *gin.Context) {
	path := c.Query("path")

	var actions []Act
	result := db.Where("name LIKE ?", path+"%").Order("rank DESC").Order("id DESC").Find(&actions)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": result.Error.Error()})
		return
	}

	c.JSON(http.StatusOK, actions)
}

func postOrUpdateAction(c *gin.Context) {
	var req ActionRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
			return
		}
	}

	name := c.Query("name")
	if name == "" {
		name = req.Name
	}
	action := c.Query("action")
	if action == "" {
		action = req.Action
	}
	hasDataPatch := len(req.Data) > 0

	if name == "" || (action == "" && !hasDataPatch) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing name and action/data"})
		return
	}

	var act Act
	result := db.Where("name = ?", name).First(&act)

	if result.Error != nil {
		// Якщо запис не знайдено – створюємо новий
		if result.Error == gorm.ErrRecordNotFound {
			act = Act{Name: name}
			if action != "" {
				applyAction(&act, action)
			}
			if hasDataPatch {
				if err := mergeActionData(&act, req.Data); err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
					return
				}
			}
			db.Create(&act)
			c.JSON(http.StatusCreated, act)
			return
		}

		// Інші помилки БД
		c.JSON(http.StatusInternalServerError, gin.H{"error": result.Error.Error()})
		return
	}

	// Оновлення існуючого запису
	if action != "" {
		applyAction(&act, action)
	}
	if hasDataPatch {
		if err := mergeActionData(&act, req.Data); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}
	db.Save(&act)

	c.JSON(http.StatusOK, act)
}

func mergeActionData(act *Act, patch map[string]interface{}) error {
	existing := map[string]interface{}{}
	if len(act.Data) > 0 {
		if err := json.Unmarshal(act.Data, &existing); err != nil {
			return fmt.Errorf("invalid existing data JSON")
		}
	}
	for k, v := range patch {
		existing[k] = v
	}
	updated, err := json.Marshal(existing)
	if err != nil {
		return fmt.Errorf("invalid data patch")
	}
	act.Data = datatypes.JSON(updated)
	return nil
}

func applyAction(act *Act, action string) {
	switch action {
	case "like":
		if act.Like != nil && *act.Like == 1 {
			val := int8(0)
			act.Like = &val
		} else {
			val := int8(1)
			act.Like = &val
		}
	case "del":
		if act.Delete != nil && *act.Delete == 1 {
			val := int8(0)
			act.Delete = &val
		} else {
			val := int8(1)
			act.Delete = &val
		}
	case "gp":
		if act.GP != nil && *act.GP == 1 {
			val := int8(0)
			act.GP = &val
		} else {
			val := int8(1)
			act.GP = &val
		}
	case "nomad":
		if act.Nomad != nil && *act.Nomad == 1 {
			val := int8(0)
			act.Nomad = &val
		} else {
			val := int8(1)
			act.Nomad = &val
		}
	case "book":
		if act.Book != nil && *act.Book == 1 {
			val := int8(0)
			act.Book = &val
		} else {
			val := int8(1)
			act.Book = &val
		}
	case "up":
		if act.Rank == nil {
			val := 1
			act.Rank = &val
		} else {
			*act.Rank++
		}
	case "down":
		if act.Rank == nil {
			val := -1
			act.Rank = &val
		} else {
			*act.Rank--
		}
	default:
		// Невідомий action – нічого не робимо
	}
}

func copyFile(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	// Створюємо цільову папку, якщо її немає
	if err := os.MkdirAll(filepath.Dir(dst), os.ModePerm); err != nil {
		return err
	}

	destinationFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer destinationFile.Close()

	_, err = io.Copy(destinationFile, sourceFile)
	return err
}

func showAllGP(c *gin.Context) {
	var actions []Act
	result := db.Where("gp = 1").Order("rank DESC").Order("id DESC").Find(&actions)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": result.Error.Error()})
		return
	}
	c.JSON(http.StatusOK, actions)
}

func showAllNomad(c *gin.Context) {
	var actions []Act
	result := db.Where("nomad = 1").Order("rank DESC").Order("id DESC").Find(&actions)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": result.Error.Error()})
		return
	}
	c.JSON(http.StatusOK, actions)
}

func showAllBook(c *gin.Context) {
	var actions []Act
	result := db.Where("book = 1").Order("rank DESC").Order("id DESC").Find(&actions)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": result.Error.Error()})
		return
	}
	c.JSON(http.StatusOK, actions)
}

func showAllLiked(c *gin.Context) {
	var actions []Act
	result := db.Where("`like` = 1").Order("rank DESC").Order("id DESC").Find(&actions)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": result.Error.Error()})
		return
	}
	c.JSON(http.StatusOK, actions)
}

func moveAllToGP(c *gin.Context) {
	var actions []Act
	result := db.Where("gp = 1").Find(&actions)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": result.Error.Error()})
		return
	}

	for _, act := range actions {
		oldPath := filepath.Join(act.Folder, act.Name)
		newPath := filepath.Join("GP", act.Name)
		if err := os.Rename(oldPath, newPath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "All GP files moved successfully"})
}

const thumbSize = 300

// resizeToFit scales src down to fit within maxSize×maxSize, preserving aspect ratio.
// Returns src unchanged if it already fits.
func resizeToFit(src image.Image, maxSize int) image.Image {
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= maxSize && h <= maxSize {
		return src
	}

	newW, newH := maxSize, maxSize
	if w >= h {
		newH = h * maxSize / w
	} else {
		newW = w * maxSize / h
	}
	if newW < 1 {
		newW = 1
	}
	if newH < 1 {
		newH = 1
	}

	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	for y := 0; y < newH; y++ {
		for x := 0; x < newW; x++ {
			srcX := bounds.Min.X + x*w/newW
			srcY := bounds.Min.Y + y*h/newH
			r, g, b, a := src.At(srcX, srcY).RGBA()
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8(r >> 8),
				G: uint8(g >> 8),
				B: uint8(b >> 8),
				A: uint8(a >> 8),
			})
		}
	}
	return dst
}

// exifInfo describes where a JPEG stores its EXIF orientation.
type exifInfo struct {
	orientation int // 1..8; 1 when the tag is absent
	valueOff    int // file offset of the tag's value, -1 when the tag is absent
	order       binary.ByteOrder
	segStart    int // file offset of the EXIF segment, -1 when there is none
	segEnd      int
	insertAt    int // where a new EXIF segment can be inserted
}

const (
	orientationTag = 0x0112
	exifHeader     = "Exif\x00\x00"
)

// parseExif only needs the leading part of the file, up to the EXIF segment.
func parseExif(b []byte) (exifInfo, error) {
	info := exifInfo{orientation: 1, valueOff: -1, segStart: -1, insertAt: 2}
	if len(b) < 4 || b[0] != 0xff || b[1] != 0xd8 {
		return info, fmt.Errorf("not a JPEG")
	}

	for i := 2; i+4 <= len(b) && b[i] == 0xff; {
		marker := b[i+1]
		if marker == 0xff { // fill byte
			i++
			continue
		}
		if marker == 0xda || marker == 0xd9 { // image data or end of image
			break
		}
		end := i + 2 + int(binary.BigEndian.Uint16(b[i+2:]))
		if end < i+4 || end > len(b) {
			return info, fmt.Errorf("malformed JPEG segment")
		}
		if marker == 0xe0 && i == 2 {
			info.insertAt = end
		}
		if marker != 0xe1 || !bytes.HasPrefix(b[i+4:end], []byte(exifHeader)) {
			i = end
			continue
		}

		tiffOff := i + 4 + len(exifHeader)
		tiff := b[tiffOff:end]
		switch {
		case bytes.HasPrefix(tiff, []byte("II*\x00")):
			info.order = binary.LittleEndian
		case bytes.HasPrefix(tiff, []byte("MM\x00*")):
			info.order = binary.BigEndian
		default:
			return info, fmt.Errorf("malformed EXIF header")
		}
		if len(tiff) < 8 {
			return info, fmt.Errorf("malformed EXIF header")
		}
		ifd := int(info.order.Uint32(tiff[4:]))
		if ifd < 8 || ifd+2 > len(tiff) {
			return info, fmt.Errorf("malformed EXIF directory")
		}
		count := int(info.order.Uint16(tiff[ifd:]))
		if ifd+2+count*12+4 > len(tiff) {
			return info, fmt.Errorf("malformed EXIF directory")
		}
		info.segStart, info.segEnd = i, end

		for k := 0; k < count; k++ {
			entry := ifd + 2 + k*12
			if info.order.Uint16(tiff[entry:]) != orientationTag {
				continue
			}
			if info.order.Uint16(tiff[entry+2:]) != 3 { // SHORT
				return info, fmt.Errorf("unexpected EXIF orientation type")
			}
			info.valueOff = tiffOff + entry + 8
			if v := int(info.order.Uint16(tiff[entry+8:])); v >= 1 && v <= 8 {
				info.orientation = v
			}
			break
		}
		return info, nil
	}
	return info, nil
}

// addOrientationTag returns a copy of the JPEG with an orientation tag added.
// It must only be used when the tag is absent (info.valueOff < 0).
func addOrientationTag(b []byte, info exifInfo, orientation int) ([]byte, error) {
	start, end := info.insertAt, info.insertAt
	order := info.order
	var tiff, entries, next []byte

	if info.segStart < 0 {
		order = binary.BigEndian
		tiff = []byte("MM\x00*\x00\x00\x00\x00")
		next = make([]byte, 4)
	} else {
		start, end = info.segStart, info.segEnd
		tiff = append(tiff, b[start+4+len(exifHeader):end]...)
		ifd := int(order.Uint32(tiff[4:]))
		size := int(order.Uint16(tiff[ifd:])) * 12
		entries = append(entries, tiff[ifd+2:ifd+2+size]...)
		next = append(next, tiff[ifd+2+size:ifd+2+size+4]...)
	}

	entry := make([]byte, 12)
	order.PutUint16(entry[0:], orientationTag)
	order.PutUint16(entry[2:], 3)
	order.PutUint32(entry[4:], 1)
	order.PutUint16(entry[8:], uint16(orientation))

	pos := 0 // entries are sorted by tag
	for pos < len(entries) && order.Uint16(entries[pos:]) < orientationTag {
		pos += 12
	}

	// Write the extended directory after the existing data instead of growing it
	// in place, so that every offset already stored in the EXIF block stays valid.
	if len(tiff)%2 != 0 {
		tiff = append(tiff, 0)
	}
	order.PutUint32(tiff[4:], uint32(len(tiff)))
	count := make([]byte, 2)
	order.PutUint16(count, uint16(len(entries)/12+1))
	tiff = append(tiff, count...)
	tiff = append(tiff, entries[:pos]...)
	tiff = append(tiff, entry...)
	tiff = append(tiff, entries[pos:]...)
	tiff = append(tiff, next...)

	segLen := 2 + len(exifHeader) + len(tiff)
	if segLen > 0xffff {
		return nil, fmt.Errorf("EXIF segment is too large")
	}
	out := make([]byte, 0, len(b)+segLen+2)
	out = append(out, b[:start]...)
	out = append(out, 0xff, 0xe1, byte(segLen>>8), byte(segLen))
	out = append(out, exifHeader...)
	out = append(out, tiff...)
	return append(out, b[end:]...), nil
}

// rotateOrientation returns the EXIF orientation after a 90° turn.
func rotateOrientation(orientation int, clockwise bool) int {
	for _, cycle := range [][]int{{1, 6, 3, 8}, {2, 7, 4, 5}} { // clockwise order
		for i, v := range cycle {
			if v != orientation {
				continue
			}
			if clockwise {
				return cycle[(i+1)%4]
			}
			return cycle[(i+3)%4]
		}
	}
	return orientation
}

// applyOrientation turns stored pixels into the upright image.
func applyOrientation(src image.Image, orientation int) image.Image {
	if orientation < 2 || orientation > 8 {
		return src
	}
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	dstW, dstH := w, h
	if orientation >= 5 {
		dstW, dstH = h, w
	}

	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		for x := 0; x < dstW; x++ {
			var sx, sy int
			switch orientation {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			dst.Set(x, y, src.At(bounds.Min.X+sx, bounds.Min.Y+sy))
		}
	}
	return dst
}

// writeFileAtomic replaces path in one step, so a failure never leaves a partial file.
func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op once renamed
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(mode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func encodeThumbnail(thumb image.Image, format string) ([]byte, error) {
	var buf bytes.Buffer
	var err error
	if format == "png" {
		err = png.Encode(&buf, thumb)
	} else {
		err = jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: 85})
	}
	return buf.Bytes(), err
}

func renderThumbnail(data []byte, orientation, maxSize int) ([]byte, error) {
	src, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	return encodeThumbnail(applyOrientation(resizeToFit(src, maxSize), orientation), format)
}

func writeThumbnail(dstPath string, thumb []byte) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return err
	}
	return writeFileAtomic(dstPath, thumb, 0644)
}

func createThumbnail(srcPath, dstPath string, maxSize int) error {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	info, _ := parseExif(data) // unreadable EXIF means the default orientation
	thumb, err := renderThumbnail(data, info.orientation, maxSize)
	if err != nil {
		return err
	}
	return writeThumbnail(dstPath, thumb)
}

// fixThumbOrientation turns a thumbnail that was made without regard to EXIF
// orientation upright, and reports whether it had to. Such a thumbnail still has
// the proportions of the stored pixels rather than those of the upright photo.
func fixThumbOrientation(srcPath, thumbPath string) (bool, error) {
	f, err := os.Open(srcPath)
	if err != nil {
		return false, err
	}
	defer f.Close()
	head, err := io.ReadAll(io.LimitReader(f, 256<<10))
	if err != nil {
		return false, err
	}
	info, err := parseExif(head)
	if err != nil || info.orientation < 5 {
		return false, nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	srcSize, _, err := image.DecodeConfig(f)
	if err != nil {
		return false, err
	}

	data, err := os.ReadFile(thumbPath)
	if err != nil {
		return false, err
	}
	thumb, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return false, err
	}
	size := thumb.Bounds()
	sideways := (srcSize.Width > srcSize.Height && size.Dx() > size.Dy()) ||
		(srcSize.Width < srcSize.Height && size.Dx() < size.Dy())
	if !sideways {
		return false, nil
	}
	fixed, err := encodeThumbnail(applyOrientation(thumb, info.orientation), format)
	if err != nil {
		return false, err
	}
	return true, writeThumbnail(thumbPath, fixed)
}

// rotateMu keeps quick repeated clicks from reading the same orientation twice.
var rotateMu sync.Mutex

func rotatePhoto(path, thumbPath string, clockwise bool) (int, error) {
	rotateMu.Lock()
	defer rotateMu.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	info, err := parseExif(data)
	if err != nil {
		return 0, err
	}
	orientation := rotateOrientation(info.orientation, clockwise)

	// Render first: a photo that cannot be decoded is left untouched.
	thumb, err := renderThumbnail(data, orientation, thumbSize)
	if err != nil {
		return 0, err
	}

	if info.valueOff >= 0 {
		// Only the two bytes of the tag change; the file itself stays in place.
		value := make([]byte, 2)
		info.order.PutUint16(value, uint16(orientation))
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return 0, err
		}
		_, err = f.WriteAt(value, int64(info.valueOff))
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return 0, err
		}
	} else {
		stat, err := os.Stat(path)
		if err != nil {
			return 0, err
		}
		updated, err := addOrientationTag(data, info, orientation)
		if err != nil {
			return 0, err
		}
		if err := writeFileAtomic(path, updated, stat.Mode().Perm()); err != nil {
			return 0, err
		}
	}

	if err := writeThumbnail(thumbPath, thumb); err != nil {
		return 0, fmt.Errorf("photo rotated, but its thumbnail was not updated: %w", err)
	}
	return orientation, nil
}

func rotateItem(c *gin.Context) {
	name := c.Query("name")
	direction := c.Query("direction")
	if direction != "left" && direction != "right" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "direction must be left or right"})
		return
	}
	safePath, err := validateItemPath(name)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid path"})
		return
	}
	if ext := strings.ToLower(filepath.Ext(safePath)); ext != ".jpg" && ext != ".jpeg" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "only JPEG photos can be rotated"})
		return
	}
	relPath, err := filepath.Rel(dir, safePath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid path"})
		return
	}

	orientation, err := rotatePhoto(safePath, filepath.Join(thumbsDir, relPath), direction == "right")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"orientation": orientation})
}

func generateThumbs(c *gin.Context) {
	var generated, fixed, skipped int
	var errs []string

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
			return nil
		}

		relPath, _ := filepath.Rel(dir, path)
		thumbPath := filepath.Join(thumbsDir, relPath)

		if _, statErr := os.Stat(thumbPath); statErr == nil {
			wasFixed, err := fixThumbOrientation(path, thumbPath)
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", relPath, err))
			} else if wasFixed {
				fixed++
			} else {
				skipped++
			}
			return nil
		}

		if err := createThumbnail(path, thumbPath, thumbSize); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", relPath, err))
			return nil
		}
		generated++
		return nil
	})

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"generated": generated,
		"fixed":     fixed,
		"skipped":   skipped,
		"errors":    errs,
	})
}

func main() {
	initConfig()
	initDB()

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

	r.Use(authMiddleware())

	r.GET("/scan", scanFolder)
	r.GET("/duplicates", findDuplicates)
	r.GET("/trash-bin", trashBin)
	r.GET("/all-gp", showAllGP)
	r.GET("/move-gp", moveAllToGP)
	r.GET("/open-item", openItem)
	r.GET("/photoshop", photoshop)
	r.GET("/all-liked", showAllLiked)
	r.GET("/all-nomad", showAllNomad)
	r.GET("/all-book", showAllBook)
	r.POST("/empty", emptyTrashBin)
	r.GET("/actions", getActionsByYear)
	r.POST("/actions", postOrUpdateAction)
	r.POST("/generate-thumbs", generateThumbs)
	r.POST("/rotate", rotateItem)

	r.Run(":" + port)
}
