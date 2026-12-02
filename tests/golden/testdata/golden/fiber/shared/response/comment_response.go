package response

import (
	"sandbox/shared/db"
)

// CommentGetResponse is the response for Comment (CommentGetResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type CommentGetResponse struct {
	ID        int64   `json:"id"`
	Content   string  `json:"content"`
	PostID    int64   `json:"post_id"`
	UserID    string  `json:"user_id"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
	DeletedAt *string `json:"deleted_at,omitempty"`
}

// ToCommentGetResponse converts a sqlc row into a typed CommentGetResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToCommentGetResponse(r db.GetCommentDetailRow) CommentGetResponse {
	out := CommentGetResponse{
		ID:        r.ID,
		Content:   r.Content,
		PostID:    r.PostID,
		UserID:    r.UserID,
		CreatedAt: formatTime(r.CreatedAt),
		UpdatedAt: formatTime(r.UpdatedAt),
		DeletedAt: formatTimePtr(r.DeletedAt),
	}
	return out
}

// ToCommentGetResponseList converts a slice of sqlc rows into a slice
// of CommentGetResponse.
func ToCommentGetResponseList(rows []db.GetCommentDetailRow) []CommentGetResponse {
	out := make([]CommentGetResponse, len(rows))
	for i := range rows {
		out[i] = ToCommentGetResponse(rows[i])
	}
	return out
}

// CommentListItem is the response for Comment (CommentListItem).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type CommentListItem struct {
	ID      int64  `json:"id"`
	Content string `json:"content"`
}

// ToCommentListItem converts a sqlc row into a typed CommentListItem.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToCommentListItem(r db.ListCommentSummaryRow) CommentListItem {
	out := CommentListItem{
		ID:      r.ID,
		Content: r.Content,
	}
	return out
}

// ToCommentListItemListItems converts a slice of sqlc rows into a slice
// of CommentListItem.
func ToCommentListItemListItems(rows []db.ListCommentSummaryRow) []CommentListItem {
	out := make([]CommentListItem, len(rows))
	for i := range rows {
		out[i] = ToCommentListItem(rows[i])
	}
	return out
}
