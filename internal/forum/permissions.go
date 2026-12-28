package forum

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var (
	errSelfReview = errors.New("cannot review your own post")
	errPostAlreadyReviewed = errors.New("review is closed for this post")
	errAlreadyVoted = errors.New("you already reviewed this post")
)

const canModerateSQL = `(
	u.is_super_admin
	OR EXISTS (
		SELECT 1
		FROM topic_admins a
		WHERE a.user_id = u.id
	)
)`

const canModerateTopicSQL = `(
	u.is_super_admin
	OR EXISTS (
		SELECT 1
		FROM topic_admins a
		WHERE a.user_id = u.id AND a.topic_id = p.topic_id
	)
)`

const reviewScopeSQL = `(
	p.status = 'pending'
	AND ` + canModerateTopicSQL + `
)`

const canReviewPostSQL = `(
	` + reviewScopeSQL + `
	AND p.author_id <> u.id
	AND NOT EXISTS (
		SELECT 1
		FROM post_reviews r
		WHERE r.post_id = p.id AND r.reviewer_id = u.id
	)
)`

const canViewPostImageSQL = `(
	p.status = 'approved'
	OR (
		u.id IS NOT NULL
		AND (p.author_id = u.id OR ` + reviewScopeSQL + `)
	)
)`

func (h *Handler) moderationSummary(ctx context.Context, userID int64) (bool, int64, error) {
	var canModerate bool
	var pendingCount int64

	err := h.db.QueryRow(
		ctx,
		`SELECT ` + canModerateSQL + `,
		        (
		            SELECT COUNT(*)
		            FROM posts p
		            WHERE ` + canReviewPostSQL + `
		        )
		FROM users u
		WHERE u.id = $1`,
		userID,
	).Scan(&canModerate, &pendingCount)

	if err != nil {
		return false, 0, err
	}

	return canModerate, pendingCount, nil
}

func lockPostForReview(ctx context.Context, tx pgx.Tx, postID, reviewerID int64) error {
	var topicID, authorID int64
	var status string

	err := tx.QueryRow(
		ctx,
		`SELECT topic_id, author_id, status
		FROM posts
		WHERE id = $1
		FOR UPDATE`,
		postID,
	).Scan(&topicID, &authorID, &status)

	if err != nil {
		return err
	}

	var isSuperAdmin bool

	err = tx.QueryRow(
		ctx,
		`SELECT is_super_admin
		FROM users
		WHERE id = $1
		FOR SHARE`,
		reviewerID,
	).Scan(&isSuperAdmin)

	if err != nil {
		return err
	}

	if !isSuperAdmin {
		var assignedUserID int64

		err = tx.QueryRow(
			ctx,
			`SELECT user_id
			FROM topic_admins
			WHERE topic_id = $1 AND user_id = $2
			FOR SHARE`,
			topicID, reviewerID,
		).Scan(&assignedUserID)

		if err != nil {
			return err
		}
	}

	if authorID == reviewerID {
		return errSelfReview
	}

	if status != "pending" {
		return errPostAlreadyReviewed
	}

	return nil
} 