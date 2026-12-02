package dto

type SendFCMRequest struct {
	Type   string   `json:"type" validate:"required,oneof=single multiple topic"`
	Tokens []string `json:"tokens"`
	Topic  string   `json:"topic"`
	Title  string   `json:"title" validate:"required"`
	Body   string   `json:"body" validate:"required"`
}

type SubscribeTopicRequest struct {
	Token string `json:"token" validate:"required"`
	Topic string `json:"topic" validate:"required"`
}
