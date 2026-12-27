package forum

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func listMyPostsError(w http.ResponseWriter, operation string, err error) {
	log.Printf("%s: %v", operation, err)
	http.Error(w, "Could not list your posts", http.StatusInternalServerError)
}

func (h *Handler) ListMyPosts(w http.ResponseWriter, r *http.Request, authorID int64) {
	w.Header().Set("Cache-Control", "private, no-store")

	query := r.URL.Query()
	status := strings.TrimSpace(query.Get("status"))

	switch status {
	case "", "pending", "approved", "rejected":
	default:
		http.Error(w, "Invalid post status", http.StatusBadRequest)
		return
	}

	limit := 20
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 50 {
			http.Error(w, "Limit must be between 1 and 50", http.StatusBadRequest)
			return
		}
		limit = n
	}

	var before *time.Time
	var beforeID int64

	if cursor := query.Get("cursor"); cursor != "" {
		rawTime, rawID, ok := strings.Cut(cursor, "_")
		t, timeErr := time.Parse(time.RFC3339Nano, rawTime)
		id, idErr := strconv.ParseInt(rawID, 10, 64)

		if !ok || timeErr != nil || idErr != nil || id <= 0 {
			http.Error(w, "Invalid post cursor", http.StatusBadRequest)
			return
		}

		before = &t
		beforeID = id
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5 * time.Second)
	defer cancel()

	rows, err := h.db.Query(
		ctx,
		`SELECT p.id, p.topic_id, t.name, p.title, p.status, 
			p.created_at, p.reviewed_at, p.published_at,
			(SELECT COUNT(*) FROM post_images i WHERE i.post_id = p.id)
		FROM posts p
		JOIN topics t ON t.id = p.topic_id
		WHERE p.author_id = $1
			AND ($2::text = '' OR p.status = $2)
			AND ($3::timestamptz IS NULL OR (p.created_at, p.id) < ($3, $4::bigint))
		ORDER BY p.created_at DESC, p.id DESC
		LIMIT $5`,
		authorID, status, before, beforeID, limit + 1,
	)

	if err != nil {
		listMyPostsError(w, "List my posts", err)
		return
	}
	defer rows.Close()

	result := myPostResponse{
		Items: make([]myPost, 0, limit + 1),
	}

	for rows.Next() {
		var post myPost

		err := rows.Scan(
			&post.ID, &post.TopicID, &post.TopicName, &post.Title, &post.Status,
			&post.CreatedAt, &post.ReviewedAt, &post.PublishedAt, &post.ImageCount,
		)
		if err != nil {
			listMyPostsError(w, "Scan my post", err)
			return
		}

		result.Items = append(result.Items, post)
	}

	if err := rows.Err(); err != nil {
		listMyPostsError(w, "Read my posts", err)
		return
	}

	if len(result.Items) > limit {
		result.Items = result.Items[:limit]
		last := result.Items[limit - 1]
		cursor := last.CreatedAt.UTC().Format(time.RFC3339Nano) + "_" + strconv.FormatInt(last.ID, 10)
		result.NextCursor = &cursor
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(result); err != nil {
		log.Printf("Write my posts response: %v", err)
	}
}