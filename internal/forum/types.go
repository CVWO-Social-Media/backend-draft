package forum

import (
	"bytes"
	"time"
)

type postInput struct {
	title   string
	content string
	images  []postImage

}

type postImage struct {
	mediaType string
	data      []byte
	altText   string
}

type createdPost struct {
	ID        int64     `json:"id"`
	TopicID   int64     `json:"topicId"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type inputError struct {
	code    int
	message string
}

type imageBuffer struct {
	buf      bytes.Buffer
	overflow bool
}

type myPost struct {
	ID int64 `json:"id"`
	TopicID int64 `json:"topicId"`
	TopicName string `json:"topicName"`
	Title string `json:"title"`
	Status string `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	ReviewedAt *time.Time `json:"reviewedAt"`
	PublishedAt *time.Time `json:"publishedAt"`
	ImageCount int64 `json:"imageCount"`
}

type myPostResponse struct {
	Items []myPost `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

type postImageInfo struct {
	ID int64 `json:"id"`
	Position int16 `json:"position"`
	MediaType string `json:"mediaType"`
	AltText string `json:"altText"`
	URL string `json:"url"`
}

type myPostDetail struct {
	myPost
	Content string `json:"content"`
	RejectionReason *string `json:"rejectionReason"`
	Images []postImageInfo `json:"images"`
}