package forum

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (h *Handler) saveReview(ctx context.Context, postID, userID int64, input reviewInput) (reviewResult, error) {
	result := reviewResult{
		ID: postID,
		Decision: input.Decision,
	}

	err := pgx.BeginFunc(ctx, h.db, func(tx pgx.Tx) error {
		if err := lockPostForReview(ctx, tx, postID, userID); err != nil {
			return err
		}

		err := tx.QueryRow(
			ctx,
			`INSERT INTO post_reviews (post_id, reviewer_id, decision, rejection_reason)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (post_id, reviewer_id) DO NOTHING
			RETURNING reviewed_at`,
			postID, userID, input.Decision, input.Reason,
		).Scan(&result.ReviewedAt)

		if errors.Is(err, pgx.ErrNoRows) {
			return errAlreadyVoted
		}
		if err != nil {
			return err
		}

		if input.Decision == "approve" {
			return tx.QueryRow(
				ctx,
				`UPDATE posts
				SET status = 'approved', reviewed_by = $2,
				    reviewed_at = $3, published_at = $3, rejection_reason = NULL
				WHERE id = $1 AND status = 'pending'
				RETURNING status, published_at`,
				postID, userID, result.ReviewedAt,
			).Scan(&result.Status, &result.Published)
		}

		var outstanding bool
		err = tx.QueryRow(
			ctx,
			`SELECT EXISTS (
			    SELECT 1
			    FROM posts p
			    JOIN users u ON u.id <> p.author_id
			    WHERE p.id = $1 AND `+canReviewPostSQL+`
			)`,
			postID,
		).Scan(&outstanding)

		if err != nil {
			return err
		}
		if outstanding {
			result.Status = "pending"
			return nil
		}

		return tx.QueryRow(
			ctx,
			`UPDATE posts
			SET status = 'rejected', reviewed_by = $2,
			    reviewed_at = $3, rejection_reason = $4
			WHERE id = $1 AND status = 'pending'
			RETURNING status`,
			postID, userID, result.ReviewedAt, input.Reason,
		).Scan(&result.Status)
	})

	return result, err
}

func (h *Handler) DecidePost(w http.ResponseWriter, r *http.Request, userID int64) {
	w.Header().Set("Cache-Control", "private, no-store")

	if !h.validOrigin(r) {
		http.Error(w, "Missing or untrusted origin", http.StatusForbidden)
		return
	}

	postID, err := strconv.ParseInt(r.PathValue("postID"), 10, 64)
	if err != nil || postID <= 0 {
		http.Error(w, "Invalid post ID", http.StatusBadRequest)
		return
	}

	var input reviewInput
	r.Body = http.MaxBytesReader(w, r.Body, 8 << 10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		http.Error(w, "Invalid review request", http.StatusBadRequest)
		return
	}

	switch input.Decision {
	case "approve":
		if input.Reason != nil {
			http.Error(w, "An approval cannot include a reason", http.StatusBadRequest)
			return
		}
	
	case "reject":
		if input.Reason == nil {
			http.Error(w, "Rejection reason required", http.StatusBadRequest)
			return
		}

		reason := strings.TrimSpace(*input.Reason)
		if reason == "" || !validText(reason, 500) {
			http.Error(w, "Reason must contain 1 to 500 characters", http.StatusBadRequest)
			return
		}
		input.Reason = &reason

	default:
		http.Error(w, "Choose approve or reject", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5 * time.Second)
	defer cancel()

	result, err := h.saveReview(ctx, postID, userID, input)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "Post not found", http.StatusNotFound)
		return

	case errors.Is(err, errSelfReview):
		http.Error(w, "You cannot review your own post", http.StatusForbidden)
		return

	case errors.Is(err, errPostAlreadyReviewed), errors.Is(err, errAlreadyVoted):
		http.Error(w, err.Error(), http.StatusConflict)
		return

	case err != nil:
		log.Printf("Decide post: %v", err)
		http.Error(w, "Could not save review", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		log.Printf("Write review result: %v", err)
	}
}