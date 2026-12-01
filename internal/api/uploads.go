package api

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/phygitalcore/backend/internal/model"
)

var allowedImages = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

func (s *Server) saveUpload(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUploadMB<<20)
	if err := r.ParseMultipartForm(s.cfg.MaxUploadMB << 20); err != nil {
		writeError(w, model.Err(400, "UPLOAD_TOO_LARGE", "Файл слишком большой"))
		return "", "", false
	}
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
	if !ok {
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
	_, _ = rand.Read(raw)
	name := hex.EncodeToString(raw) + ext
	dst, err := os.Create(filepath.Join(s.cfg.UploadDir, name))
	if err != nil {
		writeError(w, err)
		return "", "", false
	}
	defer dst.Close()
	if _, err := io.Copy(dst, file); err != nil {
		writeError(w, err)
		return "", "", false
	}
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
	updated, err := s.store.UpdateProfile(r.Context(), u.ID, u.FirstName, u.LastName, u.Phone, u.Telegram, deref(u.BirthDate), u.Bio, url)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, updated.User)
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
