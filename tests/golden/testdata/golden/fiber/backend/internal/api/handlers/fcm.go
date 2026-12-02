package handlers

import (
	"log"

	"github.com/gofiber/fiber/v3"

	"sandbox/backend/config"
	utilspkg "sandbox/backend/pkg/utils"
	dtopkg "sandbox/shared/dto"
	fcmpkg "sandbox/shared/fcm"
	rbacpkg "sandbox/shared/rbac"
	repopkg "sandbox/shared/repository"
)

type FCMController struct {
	Store       *repopkg.Store
	RBACService *rbacpkg.RBACService
}

func NewFCMController(
	store *repopkg.Store,
	rbacService *rbacpkg.RBACService,
) *FCMController {
	return &FCMController{
		Store:       store,
		RBACService: rbacService,
	}
}

// SendNotification sends a push notification via FCM.
// @Summary Send FCM notification
// @Tags FCM
// @Accept json
// @Produce json
// @Param input body dtopkg.SendFCMRequest true "Notification payload"
// @Success 200 {object} map[string]bool
// @Router /api/send-fcm [post]
func (h *FCMController) SendNotification(c fiber.Ctx) error {
	var req dtopkg.SendFCMRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_request"})
	}
	if req.Title == "" || req.Body == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "missing_content"})
	}
	ctx := c.Context()
	_ = ctx // used by the send branches below that are enabled in the YAML
	go func() {
		switch req.Type {
		case "single":
			if len(req.Tokens) > 0 {
				token := req.Tokens[0]
				if err := fcmpkg.SendToDevice(config.FCM, token, req.Title, req.Body); err != nil {
					log.Printf("FCM send error: %v", err)
				}
			}
		case "multiple":
			for _, token := range req.Tokens {
				if err := fcmpkg.SendToDevice(config.FCM, token, req.Title, req.Body); err != nil {
					log.Printf("FCM send error %s: %v", token, err)
				}
			}
		case "topic":
			if req.Topic != "" {
				_ = fcmpkg.SendToTopic(config.FCM, req.Topic, req.Title, req.Body)
			}
		}
	}()
	return c.JSON(fiber.Map{"success": true})
}

// SubscribeToTopic subscribes a device token to a FCM topic.
// @Summary Subscribe to FCM topic
// @Tags FCM
// @Accept json
// @Produce json
// @Param input body dtopkg.SubscribeTopicRequest true "Subscribe request"
// @Success 200 {object} map[string]string
// @Router /api/subscribe-to-topic [post]
func (h *FCMController) SubscribeToTopic(c fiber.Ctx) error {
	var req dtopkg.SubscribeTopicRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_request"})
	}
	if req.Token == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "token_required"})
	}
	topic := req.Topic
	if topic == "" {
		topic = "admin_default_topic"
	}
	if err := fcmpkg.SubscribeToTopic(config.FCM, []string{req.Token}, topic); err != nil {
		log.Printf("FCM subscribe error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "subscription_failed"})
	}
	return c.JSON(fiber.Map{"message": "subscribed_successfully", "topic": topic})
}

// GetUsersWithTokens returns all users that have FCM tokens.
// @Summary Get users with FCM tokens
// @Tags FCM
// @Produce json
// @Param page query int false "Page" default(1)
// @Param page_size query int false "Page size" default(10)
// @Success 200 {object} map[string]interface{}
// @Router /api/fcm-users [get]
func (h *FCMController) GetUsersWithTokens(c fiber.Ctx) error {
	// TODO: implement user listing with FCM token filter via h.Store (sqlc)
	return c.JSON(fiber.Map{"users": []interface{}{}, "count": 0})
}
