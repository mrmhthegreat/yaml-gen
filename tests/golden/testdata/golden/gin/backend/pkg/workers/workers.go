package workers

import (
	"context"
	"fmt"
	"log"

	"github.com/hibiken/asynq"
)

// SendEmailHandler handles the "SendEmail" task (queue.jobs[] entry
// "workers.SendEmailHandler"). Replace the body with your own logic.
func SendEmailHandler(ctx context.Context, t *asynq.Task) error {
	log.Printf("[workers] SendEmail: payload=%s", string(t.Payload()))
	// TODO: implement SendEmail.
	return fmt.Errorf("workers.SendEmailHandler: not implemented")
}

// ProcessImageHandler handles the "ProcessImage" task (queue.jobs[] entry
// "workers.ProcessImageHandler"). Replace the body with your own logic.
func ProcessImageHandler(ctx context.Context, t *asynq.Task) error {
	log.Printf("[workers] ProcessImage: payload=%s", string(t.Payload()))
	// TODO: implement ProcessImage.
	return fmt.Errorf("workers.ProcessImageHandler: not implemented")
}

// CleanupHandler handles the "CleanupOldData" task (queue.jobs[] entry
// "workers.CleanupHandler"). Replace the body with your own logic.
func CleanupHandler(ctx context.Context, t *asynq.Task) error {
	log.Printf("[workers] CleanupOldData: payload=%s", string(t.Payload()))
	// TODO: implement CleanupOldData.
	return fmt.Errorf("workers.CleanupHandler: not implemented")
}
