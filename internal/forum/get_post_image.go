package forum

import (
	"context"
	"crypto/sha256"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

func (h *Handler) GetPostImage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	postID, err := strconv.ParseInt(r.PathValue("postID"), 10, 64)
	if err != nil || postID <= 0 {
		http.Error(w, "Invalid post ID", http.StatusBadRequest)
		return
	}

	imageID, err := strconv.ParseInt(r.PathValue("imageID"), 10, 64)
	if err != nil || imageID <= 0 {
		http.Error(w, "Invalid image ID", http.StatusBadRequest)
		return
	}

	var tokenHash []byte
	if cookie, err := r.Cookie("cvwo_session"); err == nil && cookie.Value != "" {
		sum := sha256.Sum256([]byte(cookie.Value))
		tokenHash = sum[:]
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5 * time.Second)
	defer cancel()

	var mediaType string
	var data []byte

	err = h.db.QueryRow(
		ctx,
		`SELECT i.media_type, i.image_data
		FROM post_images i
		JOIN posts p ON p.id = i.post_id
		LEFT JOIN sessions s ON s.token_hash = $3 AND s.expires_at > NOW()
		LEFT JOIN users u ON u.id = s.user_id
		WHERE i.post_id = $1 AND i.id = $2
		  AND ` + canViewPostImageSQL,
		postID, imageID, tokenHash,
	).Scan(&mediaType, &data)

	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Image not found", http.StatusNotFound)
		return
	}

	if err != nil {
		log.Printf("Get post image: %v", err)
		http.Error(w, "Could not load image", http.StatusInternalServerError)
		return
	}

	if (mediaType != "image/jpeg" && mediaType != "image/png") ||
		http.DetectContentType(data) != mediaType {
		log.Printf("Invalid stored media type for post %d, image %d", postID, imageID)
		http.Error(w, "Could not load image", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)

	if r.Method == http.MethodHead {
		return
	}

	if _, err := w.Write(data); err != nil {
		log.Printf("Write post image: %v", err)
	}
}