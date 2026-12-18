package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/phygitalcore/backend/internal/model"
)

var allowedImages = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// Serialize image decoding and quota reservations per API process. The
// on-disk total is reconciled periodically to account for operator cleanup.
type uploadStorage struct {
	mu      sync.Mutex
	used    int64
	checked time.Time
}

func (u *uploadStorage) reserve(dir string, size, quota int64) error {
	if u.checked.IsZero() || time.Since(u.checked) > time.Minute || u.used+size > quota && time.Since(u.checked) > time.Second {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		var used int64
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if info.Mode().IsRegular() {
				used += info.Size()
			}
		}
		u.used = used
		u.checked = time.Now()
	}
	if size > quota-u.used {
		return model.Err(507, "UPLOAD_QUOTA", "Недостаточно места для загрузки файла")
	}
	u.used += size
	return nil
}

func validImage(file io.ReadSeeker, mime string) bool {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return false
	}
	cfg, format, err := image.DecodeConfig(file)
	if err != nil || "image/"+format != mime || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 12000000 {
		return false
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return false
	}
	img, actual, err := image.Decode(file)
	return err == nil && format == actual && img.Bounds().Dx() <= cfg.Width && img.Bounds().Dy() <= cfg.Height
}

func (s *Server) saveUpload(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	if !s.allow(w, r, "upload", 30, time.Minute) {
		return "", "", false
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUploadMB<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, model.Err(413, "UPLOAD_TOO_LARGE", "Запрос с файлом слишком большой"))
		} else {
			writeError(w, model.Err(400, "INVALID_MULTIPART", "Не удалось прочитать загруженный файл"))
		}
		return "", "", false
	}
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, model.Err(400, "FILE_REQUIRED", "Передайте файл в поле file"))
		return "", "", false
	}
	defer file.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	head = head[:n]
	ctype := http.DetectContentType(head)
	ext, ok := allowedImages[ctype]
	s.uploads.mu.Lock()
	defer s.uploads.mu.Unlock()
	if !ok || !validImage(file, ctype) {
		writeError(w, model.Err(415, "UNSUPPORTED_MEDIA", "Допустимы JPEG, PNG, WebP и GIF"))
		return "", "", false
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeError(w, err)
		return "", "", false
	}
	if err := os.MkdirAll(s.cfg.UploadDir, 0o755); err != nil {
		writeError(w, err)
		return "", "", false
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		writeError(w, err)
		return "", "", false
	}
	name := hex.EncodeToString(raw) + ext
	if err := s.uploads.reserve(s.cfg.UploadDir, header.Size, s.cfg.UploadQuotaMB<<20); err != nil {
		writeError(w, err)
		return "", "", false
	}
	saved := false
	defer func() {
		if !saved {
			s.uploads.used -= header.Size
		}
	}()
	dst, err := os.OpenFile(filepath.Join(s.cfg.UploadDir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		writeError(w, err)
		return "", "", false
	}
	_, copyErr := io.Copy(dst, file)
	if err := errors.Join(copyErr, dst.Close()); err != nil {
		_ = os.Remove(dst.Name())
		writeError(w, err)
		return "", "", false
	}
	saved = true
	url := "/uploads/" + name
	if s.cfg.PublicBaseURL != "" {
		url = s.cfg.PublicBaseURL + url
	}
	return url, strings.TrimSpace(header.Filename), true
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	url, name, ok := s.saveUpload(w, r)
	if !ok {
		return
	}
	writeJSON(w, 201, map[string]string{"url": url, "name": name})
}

func (s *Server) handleAvatar(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	url, _, ok := s.saveUpload(w, r)
	if !ok {
		return
	}
	updated, err := s.store.PatchProfile(r.Context(), u.ID, model.ProfilePatch{Avatar: &url})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, updated.User)
}
