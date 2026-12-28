package forum

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

func getMyPostError(w http.ResponseWriter, operation string, err error) {
	log.Printf("%s: %v", operation, err)
	http.Error(w, "Could not get your post", http.StatusInternalServerError)
}


func (h *Handler) GetMyPost(w http.ResponseWriter, r *http.Request, authorID int64) {
	w.Header().Set("Cache-Control", "private, no-store")

	postID, err := strconv.ParseInt(r.PathValue("postID"), 10, 64)
	if err != nil || postID <= 0 {
		http.Error(w, "Invalid post ID", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var post myPostDetail

	err = h.db.QueryRow(
		ctx,
		`SELECT p.id, p.topic_id, t.name, p.title, p.content, p.status,
		        p.created_at, p.reviewed_at, p.published_at, p.rejection_reason,
		        ARRAY(
		            SELECT r.rejection_reason
		            FROM post_reviews r
		            WHERE p.status = 'rejected' AND r.post_id = p.id
		              AND r.decision = 'reject'
		            ORDER BY r.reviewed_at, r.reviewer_id
		        )
		FROM posts p
		JOIN topics t ON t.id = p.topic_id
		WHERE p.id = $1 AND p.author_id = $2`,
		postID, authorID,
	).Scan(
		&post.ID, &post.TopicID, &post.TopicName, &post.Title, &post.Content,
		&post.Status, &post.CreatedAt, &post.ReviewedAt, &post.PublishedAt,
		&post.RejectionReason, &post.RejectionReasons,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Post not found", http.StatusNotFound)
		return
	}

	if err != nil {
		getMyPostError(w, "Get my post", err)
		return
	}

	rows, err := h.db.Query(
		ctx,
		`SELECT i.id, i.position, i.media_type, COALESCE(i.alt_text, '')
		FROM post_images i
		JOIN posts p ON p.id = i.post_id
		WHERE p.id = $1 AND p.author_id = $2
		ORDER BY i.position`,
		postID, authorID,
	)

	if err != nil {
		getMyPostError(w, "Get my post images", err)
		return
	}
	defer rows.Close()

	post.Images = make([]postImageInfo, 0)

	for rows.Next() {
		var img postImageInfo

		err := rows.Scan(&img.ID, &img.Position, &img.MediaType, &img.AltText)
		if err != nil {
			getMyPostError(w, "Scan my post image", err)
			return
		}

		img.URL = fmt.Sprintf("/api/v1/posts/%d/images/%d", post.ID, img.ID)
		post.Images = append(post.Images, img)
	}

	if err := rows.Err(); err != nil {
		getMyPostError(w, "Read my post images", err)
		return
	}

	post.ImageCount = int64(len(post.Images))

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(post); err != nil {
		log.Printf("Write my post response: %v", err)
	}
}