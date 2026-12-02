package response

import (
	"encoding/json"
	"sandbox/shared/db"
	types "sandbox/shared/types"
)

// PostAuthorWithPostsItem is the typed view of the Author preloaded
// relation. The sqlc row carries it as json.RawMessage; the converter
// Unmarshals it into this struct.
type PostAuthorWithPostsItem struct {
	ID       string          `json:"id"`
	Username string          `json:"username"`
	Avatar   string          `json:"avatar"`
	Posts    []UserPostsItem `json:"posts,omitempty"`
}

// PostAuthorWithPosts2Item is the typed view of the Author preloaded
// relation. The sqlc row carries it as json.RawMessage; the converter
// Unmarshals it into this struct.
type PostAuthorWithPosts2Item struct {
	ID       string          `json:"id"`
	Username string          `json:"username"`
	Fullname string          `json:"fullname"`
	Avatar   string          `json:"avatar"`
	Posts    []UserPostsItem `json:"posts,omitempty"`
}

// PostCategoryItem is the typed view of the Category preloaded
// relation. The sqlc row carries it as json.RawMessage; the converter
// Unmarshals it into this struct.
type PostCategoryItem struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// PostAuthor2Item is the typed view of the Author preloaded
// relation. The sqlc row carries it as json.RawMessage; the converter
// Unmarshals it into this struct.
type PostAuthor2Item struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Avatar   string `json:"avatar"`
}

// PostAuthorWithPosts3Item is the typed view of the Author preloaded
// relation. The sqlc row carries it as json.RawMessage; the converter
// Unmarshals it into this struct.
type PostAuthorWithPosts3Item struct {
	ID       string           `json:"id"`
	Username string           `json:"username"`
	Fullname string           `json:"fullname"`
	Avatar   string           `json:"avatar"`
	Posts    []UserPosts2Item `json:"posts,omitempty"`
}

// UserPosts2Item is the typed view of the Posts preloaded
// relation. The sqlc row carries it as json.RawMessage; the converter
// Unmarshals it into this struct.
type UserPosts2Item struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// PostTagsItem is the typed view of the Tags preloaded
// relation. The sqlc row carries it as json.RawMessage; the converter
// Unmarshals it into this struct.
type PostTagsItem struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// PostAuthor3Item is the typed view of the Author preloaded
// relation. The sqlc row carries it as json.RawMessage; the converter
// Unmarshals it into this struct.
type PostAuthor3Item struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Fullname string `json:"fullname"`
	Avatar   string `json:"avatar"`
}

// PostCategory2Item is the typed view of the Category preloaded
// relation. The sqlc row carries it as json.RawMessage; the converter
// Unmarshals it into this struct.
type PostCategory2Item struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Slug  string `json:"slug"`
}

// PostCreateResponse is the response for Post (PostCreateResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type PostCreateResponse struct {
	ID        int64                    `json:"id"`
	Title     string                   `json:"title"`
	Slug      string                   `json:"slug"`
	CreatedAt string                   `json:"created_at"`
	UpdatedAt string                   `json:"updated_at"`
	DeletedAt *string                  `json:"deleted_at,omitempty"`
	Author    *PostAuthorWithPostsItem `json:"author,omitempty"`
}

// ToPostCreateResponse converts a sqlc row into a typed PostCreateResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToPostCreateResponse(r db.GetPostForCreateWithAuthorRow) PostCreateResponse {
	out := PostCreateResponse{
		ID:        r.ID,
		Title:     r.Title,
		Slug:      r.Slug,
		CreatedAt: formatTime(r.CreatedAt),
		UpdatedAt: formatTime(r.UpdatedAt),
		DeletedAt: formatTimePtr(r.DeletedAt),
	}
	if len(r.Author) > 0 {
		var item PostAuthorWithPostsItem
		if err := json.Unmarshal(r.Author, &item); err == nil {
			out.Author = &item
		}
	}
	return out
}

// ToPostCreateResponseList converts a slice of sqlc rows into a slice
// of PostCreateResponse.
func ToPostCreateResponseList(rows []db.GetPostForCreateWithAuthorRow) []PostCreateResponse {
	out := make([]PostCreateResponse, len(rows))
	for i := range rows {
		out[i] = ToPostCreateResponse(rows[i])
	}
	return out
}

// PostGetResponse is the response for Post (PostGetResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type PostGetResponse struct {
	ID          int64                     `json:"id"`
	Title       string                    `json:"title"`
	Slug        string                    `json:"slug"`
	Content     string                    `json:"content"`
	Status      string                    `json:"status"`
	PublishedAt *string                   `json:"published_at,omitempty"`
	CreatedAt   string                    `json:"created_at"`
	UpdatedAt   string                    `json:"updated_at"`
	DeletedAt   *string                   `json:"deleted_at,omitempty"`
	Author      *PostAuthorWithPosts2Item `json:"author,omitempty"`
	Category    *PostCategoryItem         `json:"category,omitempty"`
}

// ToPostGetResponse converts a sqlc row into a typed PostGetResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToPostGetResponse(r db.GetPostDetailWithAuthorWithCategoryRow) PostGetResponse {
	out := PostGetResponse{
		ID:          r.ID,
		Title:       r.Title,
		Slug:        r.Slug,
		Content:     r.Content,
		Status:      r.Status,
		PublishedAt: formatTimePtr(r.PublishedAt),
		CreatedAt:   formatTime(r.CreatedAt),
		UpdatedAt:   formatTime(r.UpdatedAt),
		DeletedAt:   formatTimePtr(r.DeletedAt),
	}
	if len(r.Author) > 0 {
		var item PostAuthorWithPosts2Item
		if err := json.Unmarshal(r.Author, &item); err == nil {
			out.Author = &item
		}
	}
	if len(r.Category) > 0 {
		var item PostCategoryItem
		if err := json.Unmarshal(r.Category, &item); err == nil {
			out.Category = &item
		}
	}
	return out
}

// ToPostGetResponseList converts a slice of sqlc rows into a slice
// of PostGetResponse.
func ToPostGetResponseList(rows []db.GetPostDetailWithAuthorWithCategoryRow) []PostGetResponse {
	out := make([]PostGetResponse, len(rows))
	for i := range rows {
		out[i] = ToPostGetResponse(rows[i])
	}
	return out
}

// PostListItem is the response for Post (PostListItem).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type PostListItem struct {
	ID        int64            `json:"id"`
	Title     string           `json:"title"`
	Slug      string           `json:"slug"`
	Status    string           `json:"status"`
	Featured  bool             `json:"featured"`
	ViewCount int64            `json:"view_count"`
	Author    *PostAuthor2Item `json:"author,omitempty"`
}

// ToPostListItem converts a sqlc row into a typed PostListItem.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToPostListItem(r db.ListPostSummaryWithAuthorRow) PostListItem {
	out := PostListItem{
		ID:        r.ID,
		Title:     r.Title,
		Slug:      r.Slug,
		Status:    r.Status,
		Featured:  r.Featured,
		ViewCount: r.ViewCount,
	}
	if len(r.Author) > 0 {
		var item PostAuthor2Item
		if err := json.Unmarshal(r.Author, &item); err == nil {
			out.Author = &item
		}
	}
	return out
}

// ToPostListItemListItems converts a slice of sqlc rows into a slice
// of PostListItem.
func ToPostListItemListItems(rows []db.ListPostSummaryWithAuthorRow) []PostListItem {
	out := make([]PostListItem, len(rows))
	for i := range rows {
		out[i] = ToPostListItem(rows[i])
	}
	return out
}

// PostUpdateResponse is the response for Post (PostUpdateResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type PostUpdateResponse struct {
	ID        int64   `json:"id"`
	Title     string  `json:"title"`
	Slug      string  `json:"slug"`
	Status    string  `json:"status"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
	DeletedAt *string `json:"deleted_at,omitempty"`
}

// ToPostUpdateResponse converts a sqlc row into a typed PostUpdateResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToPostUpdateResponse(r db.UpdateContentRow) PostUpdateResponse {
	out := PostUpdateResponse{
		ID:        r.ID,
		Title:     r.Title,
		Slug:      r.Slug,
		Status:    r.Status,
		CreatedAt: formatTime(r.CreatedAt),
		UpdatedAt: formatTime(r.UpdatedAt),
		DeletedAt: formatTimePtr(r.DeletedAt),
	}
	return out
}

// ToPostUpdateResponseList converts a slice of sqlc rows into a slice
// of PostUpdateResponse.
func ToPostUpdateResponseList(rows []db.UpdateContentRow) []PostUpdateResponse {
	out := make([]PostUpdateResponse, len(rows))
	for i := range rows {
		out[i] = ToPostUpdateResponse(rows[i])
	}
	return out
}

// GetBySlugResponse is the response for Post (GetBySlugResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type GetBySlugResponse struct {
	ID            int64                     `json:"id"`
	Title         string                    `json:"title"`
	Slug          string                    `json:"slug"`
	Excerpt       *string                   `json:"excerpt,omitempty"`
	Content       string                    `json:"content"`
	FeaturedImage *string                   `json:"featured_image,omitempty"`
	AuthorID      string                    `json:"author_id"`
	CategoryID    *int64                    `json:"category_id,omitempty"`
	Status        string                    `json:"status"`
	Featured      bool                      `json:"featured"`
	PublishedAt   *string                   `json:"published_at,omitempty"`
	ViewCount     int64                     `json:"view_count"`
	LikeCount     int64                     `json:"like_count"`
	CommentCount  int64                     `json:"comment_count"`
	Visibility    types.Visibility          `json:"visibility"`
	Priority      *types.Priority           `json:"priority,omitempty"`
	Scores        []int64                   `json:"scores"`
	Flags         []bool                    `json:"flags"`
	Ratings       []float64                 `json:"ratings"`
	Config        types.PostConfig          `json:"config"`
	Location      *types.GeoPoint           `json:"location,omitempty"`
	Attachments   types.AttachmentList      `json:"attachments"`
	Extra         json.RawMessage           `json:"extra"`
	Meta          json.RawMessage           `json:"meta"`
	Shipping      *types.Address            `json:"shipping,omitempty"`
	Author        *PostAuthorWithPosts3Item `json:"author,omitempty"`
	Category      *PostCategoryItem         `json:"category,omitempty"`
	Tags          []PostTagsItem            `json:"tags,omitempty"`
}

// ToGetBySlugResponse converts a sqlc row into a typed GetBySlugResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToGetBySlugResponse(r db.GetPostGetBySlugWithAuthorWithCategoryWithTagsRow) GetBySlugResponse {
	out := GetBySlugResponse{
		ID:            r.ID,
		Title:         r.Title,
		Slug:          r.Slug,
		Excerpt:       r.Excerpt,
		Content:       r.Content,
		FeaturedImage: r.FeaturedImage,
		AuthorID:      r.AuthorID,
		CategoryID:    r.CategoryID,
		Status:        r.Status,
		Featured:      r.Featured,
		PublishedAt:   formatTimePtr(r.PublishedAt),
		ViewCount:     r.ViewCount,
		LikeCount:     r.LikeCount,
		CommentCount:  r.CommentCount,
		Visibility:    r.Visibility,
		Priority:      r.Priority,
		Scores:        r.Scores,
		Flags:         r.Flags,
		Ratings:       r.Ratings,
		Config:        r.Config,
		Location:      r.Location,
		Attachments:   r.Attachments,
		Extra:         r.Extra,
		Meta:          r.Meta,
		Shipping:      r.Shipping,
	}
	if len(r.Extra) > 0 {
		_ = json.Unmarshal(r.Extra, &out.Extra)
	}
	if len(r.Meta) > 0 {
		_ = json.Unmarshal(r.Meta, &out.Meta)
	}
	if len(r.Author) > 0 {
		var item PostAuthorWithPosts3Item
		if err := json.Unmarshal(r.Author, &item); err == nil {
			out.Author = &item
		}
	}
	if len(r.Category) > 0 {
		var item PostCategoryItem
		if err := json.Unmarshal(r.Category, &item); err == nil {
			out.Category = &item
		}
	}
	if len(r.Tags) > 0 {
		var items []PostTagsItem
		if err := json.Unmarshal(r.Tags, &items); err == nil {
			out.Tags = items
		}
	}
	return out
}

// ToGetBySlugResponseList converts a slice of sqlc rows into a slice
// of GetBySlugResponse.
func ToGetBySlugResponseList(rows []db.GetPostGetBySlugWithAuthorWithCategoryWithTagsRow) []GetBySlugResponse {
	out := make([]GetBySlugResponse, len(rows))
	for i := range rows {
		out[i] = ToGetBySlugResponse(rows[i])
	}
	return out
}

// GetPublishedPostsResponse is the response for Post (GetPublishedPostsResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type GetPublishedPostsResponse struct {
	ID          int64              `json:"id"`
	Title       string             `json:"title"`
	Slug        string             `json:"slug"`
	PublishedAt *string            `json:"published_at,omitempty"`
	Author      *PostAuthor3Item   `json:"author,omitempty"`
	Category    *PostCategory2Item `json:"category,omitempty"`
}

// ToGetPublishedPostsResponse converts a sqlc row into a typed GetPublishedPostsResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToGetPublishedPostsResponse(r db.ListPostGetPublishedPostsWithAuthorWithCategoryRow) GetPublishedPostsResponse {
	out := GetPublishedPostsResponse{
		ID:          r.ID,
		Title:       r.Title,
		Slug:        r.Slug,
		PublishedAt: formatTimePtr(r.PublishedAt),
	}
	if len(r.Author) > 0 {
		var item PostAuthor3Item
		if err := json.Unmarshal(r.Author, &item); err == nil {
			out.Author = &item
		}
	}
	if len(r.Category) > 0 {
		var item PostCategory2Item
		if err := json.Unmarshal(r.Category, &item); err == nil {
			out.Category = &item
		}
	}
	return out
}

// ToGetPublishedPostsResponseList converts a slice of sqlc rows into a slice
// of GetPublishedPostsResponse.
func ToGetPublishedPostsResponseList(rows []db.ListPostGetPublishedPostsWithAuthorWithCategoryRow) []GetPublishedPostsResponse {
	out := make([]GetPublishedPostsResponse, len(rows))
	for i := range rows {
		out[i] = ToGetPublishedPostsResponse(rows[i])
	}
	return out
}

// GetPostsByAuthorResponse is the response for Post (GetPostsByAuthorResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type GetPostsByAuthorResponse struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	CategoryID *int64 `json:"category_id,omitempty"`
	ViewCount  int64  `json:"view_count"`
}

// ToGetPostsByAuthorResponse converts a sqlc row into a typed GetPostsByAuthorResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToGetPostsByAuthorResponse(r db.ListPostGetPostsByAuthorRow) GetPostsByAuthorResponse {
	out := GetPostsByAuthorResponse{
		ID:         r.ID,
		Status:     r.Status,
		CategoryID: r.CategoryID,
		ViewCount:  r.ViewCount,
	}
	return out
}

// ToGetPostsByAuthorResponseList converts a slice of sqlc rows into a slice
// of GetPostsByAuthorResponse.
func ToGetPostsByAuthorResponseList(rows []db.ListPostGetPostsByAuthorRow) []GetPostsByAuthorResponse {
	out := make([]GetPostsByAuthorResponse, len(rows))
	for i := range rows {
		out[i] = ToGetPostsByAuthorResponse(rows[i])
	}
	return out
}

// GetUserPostsResponse is the response for Post (GetUserPostsResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type GetUserPostsResponse struct {
	ID          int64              `json:"id"`
	Title       string             `json:"title"`
	Slug        string             `json:"slug"`
	PublishedAt *string            `json:"published_at,omitempty"`
	Author      *PostAuthor3Item   `json:"author,omitempty"`
	Category    *PostCategory2Item `json:"category,omitempty"`
}

// ToGetUserPostsResponse converts a sqlc row into a typed GetUserPostsResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToGetUserPostsResponse(r db.ListPostGetUserPostsWithAuthorWithCategoryRow) GetUserPostsResponse {
	out := GetUserPostsResponse{
		ID:          r.ID,
		Title:       r.Title,
		Slug:        r.Slug,
		PublishedAt: formatTimePtr(r.PublishedAt),
	}
	if len(r.Author) > 0 {
		var item PostAuthor3Item
		if err := json.Unmarshal(r.Author, &item); err == nil {
			out.Author = &item
		}
	}
	if len(r.Category) > 0 {
		var item PostCategory2Item
		if err := json.Unmarshal(r.Category, &item); err == nil {
			out.Category = &item
		}
	}
	return out
}

// ToGetUserPostsResponseList converts a slice of sqlc rows into a slice
// of GetUserPostsResponse.
func ToGetUserPostsResponseList(rows []db.ListPostGetUserPostsWithAuthorWithCategoryRow) []GetUserPostsResponse {
	out := make([]GetUserPostsResponse, len(rows))
	for i := range rows {
		out[i] = ToGetUserPostsResponse(rows[i])
	}
	return out
}
