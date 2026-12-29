package api

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
)

// testJPEG is landscape, with a white top-left quarter on black.
func testJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			c := color.RGBA{A: 255}
			if x < 32 && y < 16 {
				c = color.RGBA{255, 255, 255, 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// whiteCorner returns which quarter is white: 0 top-left, then clockwise.
func whiteCorner(img image.Image) int {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	for i, p := range [][2]int{{w / 4, h / 4}, {3 * w / 4, h / 4}, {3 * w / 4, 3 * h / 4}, {w / 4, 3 * h / 4}} {
		if r, _, _, _ := img.At(p[0], p[1]).RGBA(); r > 0x8000 {
			return i
		}
	}
	return -1
}

func TestRotatePhoto(t *testing.T) {
	plain := testJPEG(t)
	info, _ := parseExif(plain)
	tagged, err := addOrientationTag(plain, info, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Little-endian EXIF with one entry before and one after the orientation tag.
	untagged := append([]byte{0xff, 0xd8, 0xff, 0xe1, 0, 46}, "Exif\x00\x00II*\x00\x08\x00\x00\x00\x02\x00"+
		"\x00\x01\x03\x00\x01\x00\x00\x00\x40\x00\x00\x00"+
		"\x28\x01\x03\x00\x01\x00\x00\x00\x02\x00\x00\x00"+"\x00\x00\x00\x00"...)
	untagged = append(untagged, plain[2:]...)

	for name, data := range map[string][]byte{"no exif": plain, "tagged": tagged, "exif without tag": untagged} {
		t.Run(name, func(t *testing.T) {
			tmp := t.TempDir()
			photo, thumb := filepath.Join(tmp, "a.jpg"), filepath.Join(tmp, "thumbs", "a.jpg")
			if err := os.WriteFile(photo, data, 0640); err != nil {
				t.Fatal(err)
			}
			steps := []struct {
				clockwise           bool
				orientation, corner int
			}{{true, 6, 1}, {true, 3, 2}, {true, 8, 3}, {true, 1, 0}, {false, 8, 3}, {false, 3, 2}}
			for _, s := range steps {
				if got, err := rotatePhoto(photo, thumb, s.clockwise); err != nil || got != s.orientation {
					t.Fatalf("orientation = %d, %v; want %d", got, err, s.orientation)
				}
				f, err := os.ReadFile(thumb)
				if err != nil {
					t.Fatal(err)
				}
				img, err := jpeg.Decode(bytes.NewReader(f))
				if err != nil {
					t.Fatal(err)
				}
				if got := whiteCorner(img); got != s.corner {
					t.Fatalf("orientation %d: white corner = %d, want %d", s.orientation, got, s.corner)
				}
				if portrait := img.Bounds().Dy() > img.Bounds().Dx(); portrait != (s.orientation >= 5) {
					t.Fatalf("orientation %d: thumbnail is %v", s.orientation, img.Bounds())
				}
			}

			after, _ := os.ReadFile(photo)
			if info, err := parseExif(after); err != nil || info.orientation != 3 {
				t.Fatalf("stored orientation = %d, %v", info.orientation, err)
			}
			scan := plain[bytes.Index(plain, []byte{0xff, 0xda}):]
			if !bytes.HasSuffix(after, scan) {
				t.Fatal("image data changed")
			}
			if st, _ := os.Stat(photo); st.Mode().Perm() != 0640 {
				t.Fatalf("mode changed to %v", st.Mode())
			}
		})
	}
}

func TestRotateMirroredOrientations(t *testing.T) {
	src, err := jpeg.Decode(bytes.NewReader(testJPEG(t)))
	if err != nil {
		t.Fatal(err)
	}
	for o := 1; o <= 8; o++ {
		right := rotateOrientation(o, true)
		if back := rotateOrientation(right, false); back != o {
			t.Errorf("%d: right then left gives %d", o, back)
		}
		want := (whiteCorner(applyOrientation(src, o)) + 1) % 4
		if got := whiteCorner(applyOrientation(src, right)); got != want {
			t.Errorf("%d -> %d: white corner = %d, want %d", o, right, got, want)
		}
	}
}

func TestRotateRejectsBrokenFile(t *testing.T) {
	photo := filepath.Join(t.TempDir(), "a.jpg")
	broken := testJPEG(t)[:200]
	os.WriteFile(photo, broken, 0644)
	if _, err := rotatePhoto(photo, photo+".thumb", true); err == nil {
		t.Fatal("expected an error")
	}
	if after, _ := os.ReadFile(photo); !bytes.Equal(after, broken) {
		t.Fatal("broken file was modified")
	}
}

func TestFixThumbOrientation(t *testing.T) {
	tmp := t.TempDir()
	photo, thumb := filepath.Join(tmp, "a.jpg"), filepath.Join(tmp, "t.jpg")
	plain := testJPEG(t)
	info, _ := parseExif(plain)
	rotated, _ := addOrientationTag(plain, info, 8)
	os.WriteFile(photo, rotated, 0644)
	os.WriteFile(thumb, plain, 0644)
	for _, want := range []bool{true, false} { // the second run must leave it alone
		if got, err := fixThumbOrientation(photo, thumb); err != nil || got != want {
			t.Fatalf("fixed = %v, %v; want %v", got, err, want)
		}
	}
	f, _ := os.ReadFile(thumb)
	img, _ := jpeg.Decode(bytes.NewReader(f))
	if whiteCorner(img) != 3 {
		t.Fatalf("white corner = %d, want 3", whiteCorner(img))
	}
}

func TestTrashPhotos(t *testing.T) {
	dir, thumbsDir := t.TempDir(), t.TempDir()
	s := &Server{dir: dir, thumbsDir: thumbsDir}
	for _, root := range []string{dir, thumbsDir} {
		os.Mkdir(filepath.Join(root, "y"), 0755)
		for _, name := range []string{"ok.jpg", "locked.jpg"} {
			os.WriteFile(filepath.Join(root, "y", name), nil, 0644)
		}
	}
	os.WriteFile(filepath.Join(thumbsDir, "y", "missing.jpg"), nil, 0644)

	acts := []Act{
		{ID: 1, Name: "y/ok.jpg"},
		{ID: 2, Name: "y/locked.jpg"},
		{ID: 3, Name: "y/missing.jpg"},
		{ID: 4, Name: "../outside.jpg"},
		{ID: 5, Name: "y"},
	}
	gone, errs := s.trashPhotos(acts, func(paths []string) ([]string, error) {
		want := []string{filepath.Join(dir, "y", "ok.jpg"), filepath.Join(dir, "y", "locked.jpg")}
		if !reflect.DeepEqual(paths, want) {
			t.Fatalf("paths = %v, want %v", paths, want)
		}
		return []string{"", "permission denied"}, nil
	})
	if !reflect.DeepEqual(gone, []uint{3, 1}) || len(errs) != 3 {
		t.Fatalf("gone = %v, errs = %v", gone, errs)
	}
	left, _ := filepath.Glob(filepath.Join(thumbsDir, "y", "*"))
	if len(left) != 1 || filepath.Base(left[0]) != "locked.jpg" {
		t.Fatalf("thumbnails left: %v", left)
	}
}

func TestServeAssets(t *testing.T) {
	dir, thumbsDir := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(dir, "a b.jpg"), testJPEG(t), 0644)
	os.WriteFile(filepath.Join(dir, "v.mp4"), []byte("video"), 0644)
	os.WriteFile(filepath.Join(filepath.Dir(dir), "secret.jpg"), testJPEG(t), 0644)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	(&Server{dir: dir, thumbsDir: thumbsDir}).RegisterAssets(r)
	for path, want := range map[string]int{
		"/assets/origin/a%20b.jpg":         200,
		"/assets/300/a%20b.jpg":            200, // rendered on demand
		"/assets/300/v.mp4":                404,
		"/assets/origin/":                  404,
		"/assets/origin/none.jpg":          404,
		"/assets/origin/%2e%2e/secret.jpg": 400,
		"/assets/300/%2e%2e%2fsecret.jpg":  400,
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Errorf("%s: status %d, want %d", path, w.Code, want)
		}
	}
	if _, err := os.Stat(filepath.Join(thumbsDir, "a b.jpg")); err != nil {
		t.Error(err)
	}
}
