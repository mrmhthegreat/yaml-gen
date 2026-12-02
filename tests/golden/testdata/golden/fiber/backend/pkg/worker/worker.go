package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/hibiken/asynq"
	workers "sandbox/backend/pkg/workers"
)

var (
	client *asynq.Client
	server *asynq.Server
)

// InitWorker wires the asynq client + server to the redis instance the
// application already uses. Pass the redis address (host:port). The
// application should call Start() after InitWorker and Stop() during
// graceful shutdown.
func InitWorker(redisAddr string) {
	client = asynq.NewClient(asynq.RedisClientOpt{Addr: redisAddr})
	server = asynq.NewServer(
		asynq.RedisClientOpt{Addr: redisAddr},
		asynq.Config{
			Concurrency: 10,
			RetryDelayFunc: func(n int, e error, t *asynq.Task) time.Duration {
				return 10 * time.Second
			},
		},
	)
}

// Enqueue pushes a task onto the queue. Pass a JSON-serialisable payload.
// The handler on the receiving side must register the task type via Start().
func Enqueue(taskType string, payload map[string]interface{}) error {
	if client == nil {
		return fmt.Errorf("worker: client not initialized — call InitWorker first")
	}
	data, _ := json.Marshal(payload)
	task := asynq.NewTask(taskType, data)
	_, err := client.Enqueue(task)
	return err
}

// Start registers the configured jobs and runs the worker server (blocking).
// Call this from your cmd/server main() after InitWorker().
func Start() {
	if server == nil {
		log.Fatal("worker: server not initialized — call InitWorker first")
	}
	mux := asynq.NewServeMux()
	mux.HandleFunc("SendEmail", workers.SendEmailHandler)
	mux.HandleFunc("ProcessImage", workers.ProcessImageHandler)
	mux.HandleFunc("CleanupOldData", workers.CleanupHandler)
	if err := server.Run(mux); err != nil {
		log.Fatalf("worker: server.Run: %v", err)
	}
}

// Stop gracefully shuts the worker down. Call during graceful shutdown.
func Stop() {
	if server != nil {
		server.Shutdown()
	}
	if client != nil {
		_ = client.Close()
	}
}

// HealthCheck returns nil when the worker is initialised + ready to enqueue.
// Wire it from your observability.ReadyChecks slice so k8s readiness fails
// until the redis-backed queue is wired.
func HealthCheck(_ context.Context) error {
	if client == nil {
		return fmt.Errorf("worker: client not initialized")
	}
	return nil
}
