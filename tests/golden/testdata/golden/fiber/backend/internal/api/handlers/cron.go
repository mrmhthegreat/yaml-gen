package handlers

import (
	"context"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	utilspkg "sandbox/backend/pkg/utils"

	repopkg "sandbox/shared/repository"

	cronpkg "sandbox/backend/pkg/corn"
)

// CronHandler exposes the cron manager over REST. Construct with
// NewCronHandler(store) — the cron.Default() manager is consulted lazily so
// the handler doesn't need to know about boot order.
type CronHandler struct {
	Store   *repopkg.Store
	Manager *cronpkg.Manager
}

// NewCronHandler wires the handler to the shared Store. The Manager is
// looked up from cron.Default() at request time so handlers don't need to
// wait for boot-time SetDefault to complete.
func NewCronHandler(store *repopkg.Store) *CronHandler {
	return &CronHandler{Store: store, Manager: cronpkg.Default()}
}

// ListJobs returns the runtime state of every scheduled job.
//
//	GET /api/cron/jobs
func (h *CronHandler) ListJobs(c fiber.Ctx) error {
	if h.Manager == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"error": "cron_manager_not_initialized",
		})
	}
	return c.JSON(fiber.Map{"jobs": h.Manager.List()})
}

// ListFunctions returns the names registered via cron.Register — the frontend
// uses this to populate a function picker when adding a new job.
//
//	GET /api/cron/functions
func (h *CronHandler) ListFunctions(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"functions": cronpkg.RegisteredNames()})
}

// createJobRequest is the body of POST /jobs.
type createJobRequest struct {
	Name        string   `json:"name"`
	Schedule    string   `json:"schedule"`
	Function    string   `json:"function"`
	Timezone    string   `json:"timezone"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

// CreateJob adds a new job (dynamic mode only). In fixed mode the call
// returns 400 with an actionable error.
//
//	POST /api/cron/jobs
func (h *CronHandler) CreateJob(c fiber.Ctx) error {
	if h.Manager == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"error": "cron_manager_not_initialized",
		})
	}
	var req createJobRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":  "invalid_body",
			"detail": err.Error(),
		})
	}
	if req.Name == "" || req.Schedule == "" || req.Function == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "missing required fields (name, schedule, function)",
		})
	}
	if err := h.Manager.Add(req.Name, req.Schedule, req.Function, req.Timezone, req.Description, req.Tags); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":  "could_not_create",
			"detail": err.Error(),
		})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"name": req.Name, "status": "scheduled"})
}

// patchJobRequest is the body of PATCH /jobs/:name.
type patchJobRequest struct {
	Action   string `json:"action"`   // "pause" | "resume" | "stop"
	Schedule string `json:"schedule"` // optional — when set, updates the schedule
	Function string `json:"function"` // optional — when set, updates the function reference
}

// PatchJob handles pause / resume / stop / update operations on one job.
//
//	PATCH /api/cron/jobs/:name
func (h *CronHandler) PatchJob(c fiber.Ctx) error {
	if h.Manager == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"error": "cron_manager_not_initialized",
		})
	}
	name := utilspkg.Param[string](c, "name")
	if name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "missing name"})
	}
	var req patchJobRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":  "invalid_body",
			"detail": err.Error(),
		})
	}
	// When schedule / function are present, update those first.
	if req.Schedule != "" || req.Function != "" {
		if err := h.Manager.Update(name, req.Schedule, req.Function); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":  "could_not_update",
				"detail": err.Error(),
			})
		}
	}
	switch req.Action {
	case "pause":
		if err := h.Manager.Pause(name); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":  "could_not_pause",
				"detail": err.Error(),
			})
		}
	case "resume":
		if err := h.Manager.Resume(name); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":  "could_not_resume",
				"detail": err.Error(),
			})
		}
	case "stop":
		if err := h.Manager.StopJob(name); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":  "could_not_stop",
				"detail": err.Error(),
			})
		}
	case "":
		// Just an update — fine.
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":  "unknown_action",
			"detail": "action must be 'pause', 'resume', or 'stop'",
		})
	}
	return c.JSON(fiber.Map{"name": name, "action": req.Action, "status": "ok"})
}

// DeleteJob removes a job from the schedule + DB (dynamic mode only).
//
//	DELETE /api/cron/jobs/:name
func (h *CronHandler) DeleteJob(c fiber.Ctx) error {
	if h.Manager == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"error": "cron_manager_not_initialized",
		})
	}
	name := utilspkg.Param[string](c, "name")
	if name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "missing name"})
	}
	if err := h.Manager.Remove(name); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":  "could_not_delete",
			"detail": err.Error(),
		})
	}
	return c.JSON(fiber.Map{"name": name, "status": "deleted"})
}

// RunJobNow triggers a one-off execution of the named job's function
// (without consulting the schedule). Useful for "Run now" buttons in the UI.
//
//	POST /api/cron/jobs/:name/run
func (h *CronHandler) RunJobNow(c fiber.Ctx) error {
	name := utilspkg.Param[string](c, "name")
	if name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "missing name"})
	}
	// Find the function reference from the manager's status list. (We can't
	// call Resolve directly on a job name — only on the function string.)
	for _, j := range h.Manager.List() {
		if j.Name == name {
			fn, err := cronpkg.Resolve(j.Function)
			if err != nil {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
					"error":  "function_not_registered",
					"detail": err.Error(),
				})
			}
			ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
			defer cancel()
			start := time.Now()
			if err := fn(ctx); err != nil {
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
					"error":  "job_failed",
					"detail": err.Error(),
				})
			}
			return c.JSON(fiber.Map{
				"name":     name,
				"status":   "ran",
				"duration": fmt.Sprintf("%s", time.Since(start)),
			})
		}
	}
	return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "job_not_found"})
}

// RegisterRoutes wires the cron REST endpoints onto the given Fiber router
// group. The router group is created in SetupRoutes with the user's
// configured middleware applied (auth + rbac, etc.). Call:
//
//	cronHandler := handlers.NewCronHandler(config.Store)
//	cronGroup := app.Group("/api/cron", authmw.New(...), rbacmw.New(...))
//	cronHandler.RegisterRoutes(cronGroup)
func (h *CronHandler) RegisterRoutes(g fiber.Router) {
	g.Get("/jobs", h.ListJobs)
	g.Get("/functions", h.ListFunctions)
	g.Post("/jobs", h.CreateJob)
	g.Patch("/jobs/:name", h.PatchJob)
	g.Delete("/jobs/:name", h.DeleteJob)
	g.Post("/jobs/:name/run", h.RunJobNow)
}
