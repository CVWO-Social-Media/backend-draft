CREATE UNIQUE INDEX post_reviews_one_per_user_idx
    ON post_reviews (post_id, reviewer_id)