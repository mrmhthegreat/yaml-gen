package response

import (
	"encoding/json"
	"sandbox/shared/db"
	types "sandbox/shared/types"
)

// UserPostsWithAuthorItem is the typed view of the Posts preloaded
// relation. The sqlc row carries it as json.RawMessage; the converter
// Unmarshals it into this struct.
type UserPostsWithAuthorItem struct {
	ID     int64           `json:"id"`
	Title  string          `json:"title"`
	Author *PostAuthorItem `json:"author,omitempty"`
}

// PostAuthorItem is the typed view of the Author preloaded
// relation. The sqlc row carries it as json.RawMessage; the converter
// Unmarshals it into this struct.
type PostAuthorItem struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

// UserPostsItem is the typed view of the Posts preloaded
// relation. The sqlc row carries it as json.RawMessage; the converter
// Unmarshals it into this struct.
type UserPostsItem struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// UserCreateResponse is the response for User (UserCreateResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type UserCreateResponse struct {
	ID        string                    `json:"id"`
	Email     string                    `json:"email"`
	Fullname  string                    `json:"fullname"`
	CreatedAt string                    `json:"created_at"`
	UpdatedAt string                    `json:"updated_at"`
	DeletedAt *string                   `json:"deleted_at,omitempty"`
	Posts     []UserPostsWithAuthorItem `json:"posts,omitempty"`
}

// ToUserCreateResponse converts a sqlc row into a typed UserCreateResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToUserCreateResponse(r db.GetUserForCreateWithPostsRow) UserCreateResponse {
	out := UserCreateResponse{
		ID:        r.ID,
		Email:     r.Email,
		Fullname:  r.Fullname,
		CreatedAt: formatTime(r.CreatedAt),
		UpdatedAt: formatTime(r.UpdatedAt),
		DeletedAt: formatTimePtr(r.DeletedAt),
	}
	if len(r.Posts) > 0 {
		var items []UserPostsWithAuthorItem
		if err := json.Unmarshal(r.Posts, &items); err == nil {
			out.Posts = items
		}
	}
	return out
}

// ToUserCreateResponseList converts a slice of sqlc rows into a slice
// of UserCreateResponse.
func ToUserCreateResponseList(rows []db.GetUserForCreateWithPostsRow) []UserCreateResponse {
	out := make([]UserCreateResponse, len(rows))
	for i := range rows {
		out[i] = ToUserCreateResponse(rows[i])
	}
	return out
}

// UserGetResponse is the response for User (UserGetResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type UserGetResponse struct {
	ID        string          `json:"id"`
	Email     string          `json:"email"`
	CreatedAt string          `json:"created_at"`
	UpdatedAt string          `json:"updated_at"`
	DeletedAt *string         `json:"deleted_at,omitempty"`
	Posts     []UserPostsItem `json:"posts,omitempty"`
}

// ToUserGetResponse converts a sqlc row into a typed UserGetResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToUserGetResponse(r db.GetUserDetailWithPostsRow) UserGetResponse {
	out := UserGetResponse{
		ID:        r.ID,
		Email:     r.Email,
		CreatedAt: formatTime(r.CreatedAt),
		UpdatedAt: formatTime(r.UpdatedAt),
		DeletedAt: formatTimePtr(r.DeletedAt),
	}
	if len(r.Posts) > 0 {
		var items []UserPostsItem
		if err := json.Unmarshal(r.Posts, &items); err == nil {
			out.Posts = items
		}
	}
	return out
}

// ToUserGetResponseList converts a slice of sqlc rows into a slice
// of UserGetResponse.
func ToUserGetResponseList(rows []db.GetUserDetailWithPostsRow) []UserGetResponse {
	out := make([]UserGetResponse, len(rows))
	for i := range rows {
		out[i] = ToUserGetResponse(rows[i])
	}
	return out
}

// UserListItem is the response for User (UserListItem).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type UserListItem struct {
	ID            string         `json:"id"`
	Username      string         `json:"username"`
	Email         string         `json:"email"`
	Fullname      string         `json:"fullname"`
	Bio           *string        `json:"bio,omitempty"`
	Avatar        string         `json:"avatar"`
	Verified      bool           `json:"verified"`
	IsActive      bool           `json:"is_active"`
	PostCount     int64          `json:"post_count"`
	FollowerCount int64          `json:"follower_count"`
	Role          types.UserRole `json:"role"`
	Home          *types.Address `json:"home,omitempty"`
	Phone         *string        `json:"phone,omitempty"`
	AuthProvider  string         `json:"auth_provider"`
	FacebookID    *string        `json:"facebook_id,omitempty"`
	GoogleID      *string        `json:"google_id,omitempty"`
	FCMToken      *string        `json:"fcm_token,omitempty"`
}

// ToUserListItem converts a sqlc row into a typed UserListItem.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToUserListItem(r db.ListUserSummaryRow) UserListItem {
	out := UserListItem{
		ID:            r.ID,
		Username:      r.Username,
		Email:         r.Email,
		Fullname:      r.Fullname,
		Bio:           r.Bio,
		Avatar:        r.Avatar,
		Verified:      r.Verified,
		IsActive:      r.IsActive,
		PostCount:     r.PostCount,
		FollowerCount: r.FollowerCount,
		Role:          r.Role,
		Home:          r.Home,
		Phone:         r.Phone,
		AuthProvider:  r.AuthProvider,
		FacebookID:    r.FacebookID,
		GoogleID:      r.GoogleID,
		FCMToken:      r.FCMToken,
	}
	return out
}

// ToUserListItemListItems converts a slice of sqlc rows into a slice
// of UserListItem.
func ToUserListItemListItems(rows []db.ListUserSummaryRow) []UserListItem {
	out := make([]UserListItem, len(rows))
	for i := range rows {
		out[i] = ToUserListItem(rows[i])
	}
	return out
}

// UserUpdateResponse is the response for User (UserUpdateResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type UserUpdateResponse struct {
	ID            string         `json:"id"`
	Username      string         `json:"username"`
	Email         string         `json:"email"`
	Fullname      string         `json:"fullname"`
	Bio           *string        `json:"bio,omitempty"`
	Avatar        string         `json:"avatar"`
	Verified      bool           `json:"verified"`
	IsActive      bool           `json:"is_active"`
	PostCount     int64          `json:"post_count"`
	FollowerCount int64          `json:"follower_count"`
	Role          types.UserRole `json:"role"`
	Home          *types.Address `json:"home,omitempty"`
	Phone         *string        `json:"phone,omitempty"`
	AuthProvider  string         `json:"auth_provider"`
	FacebookID    *string        `json:"facebook_id,omitempty"`
	GoogleID      *string        `json:"google_id,omitempty"`
	FCMToken      *string        `json:"fcm_token,omitempty"`
	CreatedAt     string         `json:"created_at"`
	UpdatedAt     string         `json:"updated_at"`
	DeletedAt     *string        `json:"deleted_at,omitempty"`
}

// ToUserUpdateResponse converts a sqlc row into a typed UserUpdateResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToUserUpdateResponse(r db.AdminUpdateUserRow) UserUpdateResponse {
	out := UserUpdateResponse{
		ID:            r.ID,
		Username:      r.Username,
		Email:         r.Email,
		Fullname:      r.Fullname,
		Bio:           r.Bio,
		Avatar:        r.Avatar,
		Verified:      r.Verified,
		IsActive:      r.IsActive,
		PostCount:     r.PostCount,
		FollowerCount: r.FollowerCount,
		Role:          r.Role,
		Home:          r.Home,
		Phone:         r.Phone,
		AuthProvider:  r.AuthProvider,
		FacebookID:    r.FacebookID,
		GoogleID:      r.GoogleID,
		FCMToken:      r.FCMToken,
		CreatedAt:     formatTime(r.CreatedAt),
		UpdatedAt:     formatTime(r.UpdatedAt),
		DeletedAt:     formatTimePtr(r.DeletedAt),
	}
	return out
}

// ToUserUpdateResponseList converts a slice of sqlc rows into a slice
// of UserUpdateResponse.
func ToUserUpdateResponseList(rows []db.AdminUpdateUserRow) []UserUpdateResponse {
	out := make([]UserUpdateResponse, len(rows))
	for i := range rows {
		out[i] = ToUserUpdateResponse(rows[i])
	}
	return out
}

// GetByEmailResponse is the response for User (GetByEmailResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type GetByEmailResponse struct {
	ID            string          `json:"id"`
	Username      string          `json:"username"`
	Email         string          `json:"email"`
	Fullname      string          `json:"fullname"`
	Bio           *string         `json:"bio,omitempty"`
	Avatar        string          `json:"avatar"`
	Verified      bool            `json:"verified"`
	IsActive      bool            `json:"is_active"`
	PostCount     int64           `json:"post_count"`
	FollowerCount int64           `json:"follower_count"`
	Role          types.UserRole  `json:"role"`
	Home          *types.Address  `json:"home,omitempty"`
	Phone         *string         `json:"phone,omitempty"`
	AuthProvider  string          `json:"auth_provider"`
	FacebookID    *string         `json:"facebook_id,omitempty"`
	GoogleID      *string         `json:"google_id,omitempty"`
	FCMToken      *string         `json:"fcm_token,omitempty"`
	Posts         []UserPostsItem `json:"posts,omitempty"`
}

// ToGetByEmailResponse converts a sqlc row into a typed GetByEmailResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToGetByEmailResponse(r db.GetUserGetByEmailWithPostsRow) GetByEmailResponse {
	out := GetByEmailResponse{
		ID:            r.ID,
		Username:      r.Username,
		Email:         r.Email,
		Fullname:      r.Fullname,
		Bio:           r.Bio,
		Avatar:        r.Avatar,
		Verified:      r.Verified,
		IsActive:      r.IsActive,
		PostCount:     r.PostCount,
		FollowerCount: r.FollowerCount,
		Role:          r.Role,
		Home:          r.Home,
		Phone:         r.Phone,
		AuthProvider:  r.AuthProvider,
		FacebookID:    r.FacebookID,
		GoogleID:      r.GoogleID,
		FCMToken:      r.FCMToken,
	}
	if len(r.Posts) > 0 {
		var items []UserPostsItem
		if err := json.Unmarshal(r.Posts, &items); err == nil {
			out.Posts = items
		}
	}
	return out
}

// ToGetByEmailResponseList converts a slice of sqlc rows into a slice
// of GetByEmailResponse.
func ToGetByEmailResponseList(rows []db.GetUserGetByEmailWithPostsRow) []GetByEmailResponse {
	out := make([]GetByEmailResponse, len(rows))
	for i := range rows {
		out[i] = ToGetByEmailResponse(rows[i])
	}
	return out
}

// GetByUsernameResponse is the response for User (GetByUsernameResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type GetByUsernameResponse struct {
	ID            string         `json:"id"`
	Username      string         `json:"username"`
	Email         string         `json:"email"`
	Fullname      string         `json:"fullname"`
	Bio           *string        `json:"bio,omitempty"`
	Avatar        string         `json:"avatar"`
	Verified      bool           `json:"verified"`
	IsActive      bool           `json:"is_active"`
	PostCount     int64          `json:"post_count"`
	FollowerCount int64          `json:"follower_count"`
	Role          types.UserRole `json:"role"`
	Home          *types.Address `json:"home,omitempty"`
	Phone         *string        `json:"phone,omitempty"`
	AuthProvider  string         `json:"auth_provider"`
	FacebookID    *string        `json:"facebook_id,omitempty"`
	GoogleID      *string        `json:"google_id,omitempty"`
	FCMToken      *string        `json:"fcm_token,omitempty"`
}

// ToGetByUsernameResponse converts a sqlc row into a typed GetByUsernameResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToGetByUsernameResponse(r db.GetUserGetByUsernameRow) GetByUsernameResponse {
	out := GetByUsernameResponse{
		ID:            r.ID,
		Username:      r.Username,
		Email:         r.Email,
		Fullname:      r.Fullname,
		Bio:           r.Bio,
		Avatar:        r.Avatar,
		Verified:      r.Verified,
		IsActive:      r.IsActive,
		PostCount:     r.PostCount,
		FollowerCount: r.FollowerCount,
		Role:          r.Role,
		Home:          r.Home,
		Phone:         r.Phone,
		AuthProvider:  r.AuthProvider,
		FacebookID:    r.FacebookID,
		GoogleID:      r.GoogleID,
		FCMToken:      r.FCMToken,
	}
	return out
}

// ToGetByUsernameResponseList converts a slice of sqlc rows into a slice
// of GetByUsernameResponse.
func ToGetByUsernameResponseList(rows []db.GetUserGetByUsernameRow) []GetByUsernameResponse {
	out := make([]GetByUsernameResponse, len(rows))
	for i := range rows {
		out[i] = ToGetByUsernameResponse(rows[i])
	}
	return out
}

// GetActiveAuthorsResponse is the response for User (GetActiveAuthorsResponse).
// This is NOT an alias of the sqlc row — it is a real struct so that:
//   - hidden fields (Password, Token, ...) are physically absent from the
//     SELECT AND from the response struct — only fields listed in
//     `fields:` are emitted;
//   - time fields are exposed as RFC3339 strings, not time.Time;
//   - preloaded relations are typed structs, not json.RawMessage bytes.
type GetActiveAuthorsResponse struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Verified bool   `json:"verified"`
}

// ToGetActiveAuthorsResponse converts a sqlc row into a typed GetActiveAuthorsResponse.
//
// Preloaded relations arrive as json.RawMessage (one column per relation —
// the value is the json_agg(...) or to_json(...) result from the correlated
// subquery in queries.sql). They are Unmarshalled here into typed nested
// structs. Unmarshal failures are silently skipped so a single bad row of
// one relation never breaks the whole response — log them yourself if you
// want visibility.
func ToGetActiveAuthorsResponse(r db.ListUserGetActiveAuthorsRow) GetActiveAuthorsResponse {
	out := GetActiveAuthorsResponse{
		ID:       r.ID,
		Email:    r.Email,
		Verified: r.Verified,
	}
	return out
}

// ToGetActiveAuthorsResponseList converts a slice of sqlc rows into a slice
// of GetActiveAuthorsResponse.
func ToGetActiveAuthorsResponseList(rows []db.ListUserGetActiveAuthorsRow) []GetActiveAuthorsResponse {
	out := make([]GetActiveAuthorsResponse, len(rows))
	for i := range rows {
		out[i] = ToGetActiveAuthorsResponse(rows[i])
	}
	return out
}
