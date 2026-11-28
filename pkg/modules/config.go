package modules

import (
        "github.com/yourorg/yaml-gen/pkg/coercion"
        "github.com/yourorg/yaml-gen/pkg/errors"
)

// ValidationError is the per-module validation result. It's a type alias
// so every module's Validate() returns the same shape AND so callers can
// convert to errors.ValidationError trivially.
type ValidationError = errors.ValidationError

// Severity constants are re-exported for the same reason.
const (
        SeverityError   = errors.SeverityError
        SeverityWarning = errors.SeverityWarning
)

// Config is the root config struct that every module's Validate() receives.
// It carries pointers to every other top-level module so a cross-check
// ("rbac.enabled requires authentication.enabled") can read either side.
//
// NOTE: this struct is the modules-package mirror of config.Config in
// pkg/config. They are kept separate so `pkg/modules` can be imported by
// downstream code generators WITHOUT pulling in the loader (and its
// yaml.v3 dependency) at runtime — they just construct a Config value
// from their own data source and call Validate() on each module.
type Config struct {
        Project        *Project
        Helpers        *Helpers
        Session        *Session
        Email          *Email
        I18N           *I18N
        TemplateEngine *TemplateEngine
        StaticFiles    *StaticFiles
        Server         *Server
        Features       *Features
        Database       *Database
        Redis          *Redis
        Swagger        *Swagger
        Share          *Share
        Authentication *Authentication
        Middleware      *Middleware
        RBAC           *RBAC
        Enums          []Enum
        Structs        []Struct
        Models         []Model
        IMAP           *IMAP
        Storage        *Storage
        Chat           *Chat
        FCM            *FCM
        Notifications  *Notifications
        WebSocket      *WebSocket
        Queue          *Queue
        Webhooks       *Webhooks
        SSE            *SSE
        Cron           *Cron
        CI             *CI
        Security       *Security
        Deployment     *Deployment
        Observability  *Observability
        Payment        *Payment

        // Registry is the global enum/struct registry used during model field
        // coercion. Populated by config.Load(); tests can populate it
        // directly to drive modules.Model.Validate().
        Registry *coercion.Registry
}

// findModel returns the model whose name matches, or nil.
func (c *Config) findModel(name string) *Model {
        for i := range c.Models {
                if c.Models[i].Name == name {
                        return &c.Models[i]
                }
        }
        return nil
}
