package handlers

import (
	"context"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"time"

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
func (h *CronHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil {
		utilspkg.JSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "cron_manager_not_initialized",
		})
		return
	}
	utilspkg.JSON(w, http.StatusOK, map[string]any{"jobs": h.Manager.List()})
	return
}

// ListFunctions returns the names registered via cron.Register — the frontend
// uses this to populate a function picker when adding a new job.
//
//	GET /api/cron/functions
func (h *CronHandler) ListFunctions(w http.ResponseWriter, r *http.Request) {
	utilspkg.JSON(w, http.StatusOK, map[string]any{"functions": cronpkg.RegisteredNames()})
	return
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
func (h *CronHandler) CreateJob(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil {
		utilspkg.JSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "cron_manager_not_initialized",
		})
		return
	}
	var req createJobRequest
	if err := utilspkg.BindBody(r, &req); err != nil {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{
			"error":  "invalid_body",
			"detail": err.Error(),
		})
		return
	}
	if req.Name == "" || req.Schedule == "" || req.Function == "" {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{
			"error": "missing required fields (name, schedule, function)",
		})
		return
	}
	if err := h.Manager.Add(req.Name, req.Schedule, req.Function, req.Timezone, req.Description, req.Tags); err != nil {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{
			"error":  "could_not_create",
			"detail": err.Error(),
		})
		return
	}
	utilspkg.JSON(w, http.StatusCreated, map[string]any{"name": req.Name, "status": "scheduled"})
	return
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
func (h *CronHandler) PatchJob(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil {
		utilspkg.JSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "cron_manager_not_initialized",
		})
		return
	}
	name := utilspkg.Param[string](r, "name")
	if name == "" {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "missing name"})
		return
	}
	var req patchJobRequest
	if err := utilspkg.BindBody(r, &req); err != nil {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{
			"error":  "invalid_body",
			"detail": err.Error(),
		})
		return
	}
	// When schedule / function are present, update those first.
	if req.Schedule != "" || req.Function != "" {
		if err := h.Manager.Update(name, req.Schedule, req.Function); err != nil {
			utilspkg.JSON(w, http.StatusBadRequest, map[string]any{
				"error":  "could_not_update",
				"detail": err.Error(),
			})
			return
		}
	}
	switch req.Action {
	case "pause":
		if err := h.Manager.Pause(name); err != nil {
			utilspkg.JSON(w, http.StatusBadRequest, map[string]any{
				"error":  "could_not_pause",
				"detail": err.Error(),
			})
			return
		}
	case "resume":
		if err := h.Manager.Resume(name); err != nil {
			utilspkg.JSON(w, http.StatusBadRequest, map[string]any{
				"error":  "could_not_resume",
				"detail": err.Error(),
			})
			return
		}
	case "stop":
		if err := h.Manager.StopJob(name); err != nil {
			utilspkg.JSON(w, http.StatusBadRequest, map[string]any{
				"error":  "could_not_stop",
				"detail": err.Error(),
			})
			return
		}
	case "":
		// Just an update — fine.
	default:
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{
			"error":  "unknown_action",
			"detail": "action must be 'pause', 'resume', or 'stop'",
		})
		return
	}
	utilspkg.JSON(w, http.StatusOK, map[string]any{"name": name, "action": req.Action, "status": "ok"})
	return
}

// DeleteJob removes a job from the schedule + DB (dynamic mode only).
//
//	DELETE /api/cron/jobs/:name
func (h *CronHandler) DeleteJob(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil {
		utilspkg.JSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "cron_manager_not_initialized",
		})
		return
	}
	name := utilspkg.Param[string](r, "name")
	if name == "" {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "missing name"})
		return
	}
	if err := h.Manager.Remove(name); err != nil {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{
			"error":  "could_not_delete",
			"detail": err.Error(),
		})
		return
	}
	utilspkg.JSON(w, http.StatusOK, map[string]any{"name": name, "status": "deleted"})
	return
}

// RunJobNow triggers a one-off execution of the named job's function
// (without consulting the schedule). Useful for "Run now" buttons in the UI.
//
//	POST /api/cron/jobs/:name/run
func (h *CronHandler) RunJobNow(w http.ResponseWriter, r *http.Request) {
	name := utilspkg.Param[string](r, "name")
	if name == "" {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "missing name"})
		return
	}
	// Find the function reference from the manager's status list. (We can't
	// call Resolve directly on a job name — only on the function string.)
	for _, j := range h.Manager.List() {
		if j.Name == name {
			fn, err := cronpkg.Resolve(j.Function)
			if err != nil {
				utilspkg.JSON(w, http.StatusNotFound, map[string]any{
					"error":  "function_not_registered",
					"detail": err.Error(),
				})
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			defer cancel()
			start := time.Now()
			if err := fn(ctx); err != nil {
				utilspkg.JSON(w, http.StatusInternalServerError, map[string]any{
					"error":  "job_failed",
					"detail": err.Error(),
				})
				return
			}
			utilspkg.JSON(w, http.StatusOK, map[string]any{
				"name":     name,
				"status":   "ran",
				"duration": fmt.Sprintf("%s", time.Since(start)),
			})
			return
		}
	}
	utilspkg.JSON(w, http.StatusNotFound, map[string]any{"error": "job_not_found"})
	return
}

// RegisterRoutes wires the cron REST endpoints onto the given Fiber router
// group. The router group is created in SetupRoutes with the user's
// configured middleware applied (auth + rbac, etc.). Call:
//
//	cronHandler := handlers.NewCronHandler(config.Store)
//	cronGroup := app.Group("/api/cron", authmw.New(...), rbacmw.New(...))
//	cronHandler.RegisterRoutes(cronGroup)
func (h *CronHandler) RegisterRoutes(g chi.Router) {
	g.Get("/jobs", h.ListJobs)
	g.Get("/functions", h.ListFunctions)
	g.Post("/jobs", h.CreateJob)
	g.Patch("/jobs/:name", h.PatchJob)
	g.Delete("/jobs/:name", h.DeleteJob)
	g.Post("/jobs/:name/run", h.RunJobNow)
}
