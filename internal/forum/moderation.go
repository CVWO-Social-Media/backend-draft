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

func moderationJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("Write moderation response: %v", err)
	}
}

func moderationError(w http.ResponseWriter, err error) {
	log.Printf("Load moderation: %v", err)
	http.Error(w, "Could not load moderation", http.StatusInternalServerError)
}

func (h *Handler) GetModerationSummary(w http.ResponseWriter, r *http.Request, userID int64) {
	w.Header().Set("Cache-Control", "private, no-store")

	ctx, cancel := context.WithTimeout(r.Context(), 5 * time.Second)
	defer cancel()

	canModerate, count, err := h.moderationSummary(ctx, userID)
	if err != nil {
		moderationError(w, err)
		return
	}

	moderationJSON(w, map[string]any{
		"canModerate": canModerate,
		"pendingCount": count,
	})
}

func (h *Handler) ReviewPosts(w http.ResponseWriter, r *http.Request, userID int64) {
	w.Header().Set("Cache-Control", "private, no-store")

	var postID, topicID, afterID int64
	var afterTime *time.Time
	var err error

	if raw := r.PathValue("postID"); raw != "" {
		postID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || postID <= 0 {
			http.Error(w, "Invalid post ID", http.StatusBadRequest)
			return
		}
	} else {
		q := r.URL.Query()
		if status := q.Get("status"); status != "" && status != "pending" {
			http.Error(w, "Only pending posts are available for review", http.StatusBadRequest)
			return
		}

		if q.Has("topicId") {
			topicID, err = strconv.ParseInt(q.Get("topicId"), 10, 64)
			if err != nil || topicID <= 0 {
				http.Error(w, "Invalid topic ID", http.StatusBadRequest)
				return
			}
		}

		if q.Has("cursor") {
			stamp, id, ok := strings.Cut(q.Get("cursor"), ",")
			micros, timeErr := strconv.ParseInt(stamp, 10, 64)
			afterID, err = strconv.ParseInt(id, 10, 64)
			if !ok || timeErr != nil || err != nil || afterID <= 0 {
				http.Error(w, "Invalid cursor", http.StatusBadRequest)
				return
			}

			created := time.UnixMicro(micros)
			afterTime = &created
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5 * time.Second)
	defer cancel()

	if postID == 0 {
		var allowed bool
		err = h.db.QueryRow(
			ctx,
			`SELECT ` + canModerateSQL + ` FROM users u WHERE u.id = $1`, 
			userID,
		).Scan(&allowed)
		if err != nil {
			moderationError(w, err)
			return
		}
		if !allowed {
			http.Error(w, "Reviewer access required", http.StatusForbidden)
			return
		}
	}

	rows, err := h.db.Query(
		ctx,
		`SELECT p.id, p.topic_id, t.name, author.username, p.title, p.content,
		        p.status, p.created_at, ` + canReviewPostSQL + `,
		        COALESCE((
		            SELECT jsonb_agg(jsonb_build_object(
		                'id', i.id, 'position', i.position,
		                'mediaType', i.media_type, 'altText', COALESCE(i.alt_text, ''),
		                'url', '/api/v1/posts/' || p.id::text || '/images/' || i.id::text
		            ) ORDER BY i.position)
		            FROM post_images i WHERE i.post_id = p.id
		        ), '[]'::jsonb)
		FROM posts p
		JOIN topics t ON t.id = p.topic_id
		JOIN users author ON author.id = p.author_id
		JOIN users u ON u.id = $1
		WHERE ` + reviewScopeSQL + `
		  AND ($2::bigint = 0 OR p.id = $2)
		  AND ($3::bigint = 0 OR p.topic_id = $3)
		  AND ($4::timestamptz IS NULL OR (p.created_at, p.id) > ($4, $5))
		ORDER BY p.created_at, p.id
		LIMIT 21`,
		userID, postID, topicID, afterTime, afterID,
	)
	if err != nil {
		moderationError(w, err)
		return
	}
	defer rows.Close()

	items := make([]reviewPost, 0, 21)
	for rows.Next() {
		var p reviewPost
		err := rows.Scan(
			&p.ID, &p.TopicID, &p.TopicName, &p.Author, &p.Title, &p.Content,
			&p.Status, &p.CreatedAt, &p.CanApprove, &p.Images,
		)
		if err != nil {
			moderationError(w, err)
			return
		}

		p.CanReject = p.CanApprove
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		moderationError(w, err)
		return
	}

	if postID != 0 {
		if len(items) == 0 {
			http.Error(w, "Post not found", http.StatusNotFound)
			return
		}
		moderationJSON(w, items[0])
		return
	}


	var nextCursor *string
	if len(items) > 20 {
		items = items[:20]
		last := items[19]
		cursor := strconv.FormatInt(last.CreatedAt.UnixMicro(), 10) + "," + strconv.FormatInt(last.ID, 10)
		nextCursor = &cursor
	}

	moderationJSON(w, map[string]any{
		"items": items, 
		"nextCursor": nextCursor,
	})
}