CREATE TABLE post_reviews (
    post_id BIGINT NOT NULL
        REFERENCES posts(id) ON DELETE CASCADE,
    reviewer_id BIGINT NOT NULL
        REFERENCES users(id) ON DELETE RESTRICT,
    decision TEXT NOT NULL,
    rejection_reason VARCHAR(500),
    reviewed_at TIMESTAMPTZ NOT NULL DEFAULT CLOCK_TIMESTAMP(),

    PRIMARY KEY (post_id, reviewer_id),

    CONSTRAINT post_reviews_decision_valid
        CHECK (decision IN ('approve', 'reject')),

    CONSTRAINT post_reviews_reason_valid
        CHECK (
            (decision = 'approve' AND rejection_reason IS NULL)
            OR (
                decision = 'reject'
                AND rejection_reason IS NOT NULL
                AND rejection_reason ~ '[^[:space:]]'
            )
        )
);

CREATE UNIQUE INDEX post_reviews_one_approval_idx
    ON post_reviews (post_id)
    WHERE decision = 'approve';

CREATE INDEX post_reviews_reviewer_idx
    ON post_reviews (reviewer_id, post_id);

INSERT INTO post_reviews (
    post_id, reviewer_id, decision, rejection_reason, reviewed_at
)
SELECT id, reviewed_by,
       CASE status WHEN 'approved' THEN 'approve' ELSE 'reject' END,
       rejection_reason, reviewed_at
FROM posts
WHERE status IN ('approved', 'rejected');