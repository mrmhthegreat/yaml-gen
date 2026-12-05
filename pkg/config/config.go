// Package config is the top-level entry point: Load(path) parses the YAML,
// runs every coercion pass, and runs every module's Validate() + the
// cross-module dependency matrix.
//
// Load() returns one Config value with every top-level section decoded
// into a typed modules.* struct. The Config also carries a
// *coercion.Registry populated during the load (every enum/struct declared
// at the top level OR inline on a model field is registered) so a
// downstream generator can resolve `type: Visibility` references.
package config

import (
	"fmt"
	"os"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/errors"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// Config is the loaded, coerced, validated master config.
//
// Each public field is a typed pointer to one top-level section. NIL
// when the section was absent from the YAML; never nil-wrapped-but-zero
// — that would make "absent" indistinguishable from "explicitly disabled",
// which the dependency matrix needs to tell apart.
type Config struct {
	Project        modules.Project
	Helpers        modules.Helpers
	Session        *modules.Session
	Email          *modules.Email
	I18N           *modules.I18N
	TemplateEngine *modules.TemplateEngine
	StaticFiles    *modules.StaticFiles
	Server         modules.Server
	Features       modules.Features
	Database       modules.Database
	Redis          *modules.Redis
	Swagger        *modules.Swagger
	Share          *modules.Share
	Authentication *modules.Authentication
	Middleware     *modules.Middleware
	RBAC           *modules.RBAC
	Enums          []modules.Enum
	Structs        []modules.Struct
	Models         []modules.Model
	IMAP           *modules.IMAP
	Storage        *modules.Storage
	Chat           *modules.Chat
	FCM            *modules.FCM
	Notifications  *modules.Notifications
	WebSocket      *modules.WebSocket
	Queue          *modules.Queue
	Webhooks       *modules.Webhooks
	SSE            *modules.SSE
	SEO            *modules.SEO
	Cron           *modules.Cron
	CI             *modules.CI
	Security       *modules.Security
	Deployment     *modules.Deployment
	Observability  *modules.Observability
	Payment        *modules.Payment

	// Registry tracks every enum + struct declared across the config so
	// a field that says `type: Visibility` can resolve to a globally-
	// registered enum from SECTION 5. One Registry per Config load —
	// never shared across loads.
	Registry *coercion.Registry

	// ValidationErrors holds every problem found during Load() AND every
	// per-module Validate() AND every cross-module check. SeverityError
	// means generation would fail; SeverityWarning means a fix is
	// recommended.
	ValidationErrors *errors.ErrorList

	// Raw is the entire decoded YAML as a generic map[string]interface{}.
	// Populated during Load() so downstream generators can walk fields
	// the typed modules don't surface (e.g. discover every *_env key
	// across the whole config for k8s ConfigMap/Secret extraction).
	Raw map[string]interface{}

	// modulesConfig is the modules-package view of the same config (used
	// to call modules.Model.Validate without re-deriving the struct).
	modulesConfig *modules.Config
}

// rawConfig is the YAML shape we decode into first. Every field is a
// pointer so an ABSENT section stays nil (vs. zero-value-but-present).
type rawConfig struct {
	Project        *modules.Project        `yaml:"project"`
	Helpers        *modules.Helpers        `yaml:"helpers"`
	Session        *modules.Session        `yaml:"session"`
	Email          *modules.Email          `yaml:"email"`
	I18N           *modules.I18N           `yaml:"i18n"`
	TemplateEngine *modules.TemplateEngine `yaml:"template_engine"`
	StaticFiles    *modules.StaticFiles    `yaml:"static_files"`
	Server         *modules.Server         `yaml:"server"`
	Features       *modules.Features       `yaml:"features"`
	Database       *modules.Database       `yaml:"database"`
	Redis          *modules.Redis          `yaml:"redis"`
	Swagger        *modules.Swagger        `yaml:"swagger"`
	Share          *modules.Share          `yaml:"share"`
	Authentication *modules.Authentication `yaml:"authentication"`
	Middleware     *modules.Middleware     `yaml:"middleware"`
	RBAC           *modules.RBAC           `yaml:"rbac"`
	Enums          []modules.Enum          `yaml:"enums"`
	Structs        []modules.Struct        `yaml:"structs"`
	Models         []modules.Model         `yaml:"models"`
	IMAP           *modules.IMAP           `yaml:"imap"`
	Storage        *modules.Storage        `yaml:"storage"`
	Chat           *modules.Chat           `yaml:"chat"`
	FCM            *modules.FCM            `yaml:"fcm"`
	Notifications  *modules.Notifications  `yaml:"notifications"`
	WebSocket      *modules.WebSocket      `yaml:"websocket"`
	Queue          *modules.Queue          `yaml:"queue"`
	Webhooks       *modules.Webhooks       `yaml:"webhooks"`
	SSE            *modules.SSE            `yaml:"sse"`
	SEO            *modules.SEO            `yaml:"seo"`
	Cron           *modules.Cron           `yaml:"cron"`
	CI             *modules.CI             `yaml:"ci"`
	Security       *modules.Security       `yaml:"security"`
	Deployment     *modules.Deployment     `yaml:"deployment"`
	Observability  *modules.Observability  `yaml:"observability"`
	Payment        *modules.Payment        `yaml:"payment"`
}

// Load reads, decodes, coerces, and validates one master config file.
// Returns the typed Config on success. Returns an error ONLY if the file
// can't be read or the YAML is unparseable — every semantic problem is
// accumulated in Config.ValidationErrors instead, so the caller can see
// the FULL list from one Load() call.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return LoadBytes(data, path)
}

// LoadBytes is the same as Load but takes the YAML bytes directly. The
// `source` argument is purely for error messages.
func LoadBytes(data []byte, source string) (*Config, error) {
	errs := errors.New()
	cfg := &Config{
		Registry:         coercion.NewRegistry(),
		ValidationErrors: errs,
	}

	var raw rawConfig
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse %s: %w", source, err)
	}

	// Also decode the YAML into a generic map[string]interface{} so
	// downstream generators can walk fields the typed modules don't
	// surface (e.g. k8s env-var discovery scans every *_env key).
	// Decode failure here is non-fatal — Raw stays nil and the k8s
	// generator falls back to empty ConfigMap/Secret lists.
	var rawMap map[string]interface{}
	_ = yaml.Unmarshal(data, &rawMap)
	cfg.Raw = rawMap

	// 1. Move decoded sections onto Config.
	if raw.Project != nil {
		cfg.Project = *raw.Project
	} else {
		errs.AddError("project", "project", "project.required",
			"top-level `project:` block is required.")
	}
	if raw.Helpers != nil {
		cfg.Helpers = *raw.Helpers
	}
	cfg.Session = raw.Session
	cfg.Email = raw.Email
	cfg.I18N = raw.I18N
	cfg.TemplateEngine = raw.TemplateEngine
	cfg.StaticFiles = raw.StaticFiles
	if raw.Server != nil {
		cfg.Server = *raw.Server
	}
	if raw.Features != nil {
		cfg.Features = *raw.Features
	}
	if raw.Database != nil {
		cfg.Database = *raw.Database
	}
	cfg.Redis = raw.Redis
	cfg.Swagger = raw.Swagger
	cfg.Share = raw.Share
	cfg.Authentication = raw.Authentication
	cfg.Middleware = raw.Middleware
	cfg.RBAC = raw.RBAC
	cfg.Enums = raw.Enums
	cfg.Structs = raw.Structs
	cfg.Models = raw.Models
	cfg.IMAP = raw.IMAP
	cfg.Storage = raw.Storage
	cfg.Chat = raw.Chat
	cfg.FCM = raw.FCM
	cfg.Notifications = raw.Notifications
	cfg.WebSocket = raw.WebSocket
	cfg.Queue = raw.Queue
	cfg.Webhooks = raw.Webhooks
	cfg.SSE = raw.SSE
	cfg.SEO = raw.SEO
	cfg.Cron = raw.Cron
	cfg.CI = raw.CI
	cfg.Security = raw.Security
	cfg.Deployment = raw.Deployment
	cfg.Observability = raw.Observability
	cfg.Payment = raw.Payment

	// 2. Register top-level enums + structs so model fields can reference
	//    them by name. (Inline enum/struct declared on a model field are
	//    registered lazily inside CoerceField().)
	for i := range cfg.Enums {
		e := &cfg.Enums[i]
		// Find any duplicate name early.
		cfg.Registry.RegisterEnum(&coercion.EnumSpec{
			Name:    e.Name,
			Values:  e.Values,
			Default: e.Default,
		}, "", "enums["+e.Name+"]", errs)
	}
	for i := range cfg.Structs {
		s := &cfg.Structs[i]
		// Convert []map[string]any to []Field (coercion.StructSpec expects fields as map).
		fields := make([]map[string]any, 0, len(s.Fields))
		fields = append(fields, s.Fields...)
		cfg.Registry.RegisterStruct(&coercion.StructSpec{
			Name:   s.Name,
			Fields: fields,
		}, "", "structs["+s.Name+"]", errs)
	}

	// Per-model structs (Post.structs[]: ...) must ALSO be registered so a
	// field that says `type: PostConfig` (or `type: "[]Attachment"`)
	// resolves to the model's own struct, not to nothing.
	for i := range cfg.Models {
		m := &cfg.Models[i]
		for _, ms := range m.Structs {
			cfg.Registry.RegisterStruct(&ms, m.Name, "models["+m.Name+"].structs["+ms.Name+"]", errs)
		}
	}

	// 3. Per-model coercion + ID/auth field injection (the "use coercions,
	//    don't define struct options" rule from m.yaml).
	ensureModelFields(cfg, errs)

	// 4. Build the modules-package view and run every module's Validate().
	cfg.modulesConfig = buildModulesConfig(cfg)
	runAllModuleValidators(cfg, errs)

	// 5. Cross-module dependency matrix.
	validateDependencyMatrix(cfg, errs)

	return cfg, nil
}

// buildModulesConfig constructs a modules.Config (the view every module's
// Validate() takes) from this loader's Config. Most fields are pointer
// aliases — they share storage with the loader's Config so coercions
// written by modules.Model.Validate() (which mutates m.ResolvedFields)
// are visible everywhere.
func buildModulesConfig(c *Config) *modules.Config {
	mc := &modules.Config{
		Project:        &c.Project,
		Helpers:        &c.Helpers,
		Session:        c.Session,
		Email:          c.Email,
		I18N:           c.I18N,
		TemplateEngine: c.TemplateEngine,
		StaticFiles:    c.StaticFiles,
		Server:         &c.Server,
		Features:       &c.Features,
		Database:       &c.Database,
		Redis:          c.Redis,
		Swagger:        c.Swagger,
		Share:          c.Share,
		Authentication: c.Authentication,
		Middleware:     c.Middleware,
		RBAC:           c.RBAC,
		Enums:          c.Enums,
		Structs:        c.Structs,
		Models:         c.Models,
		IMAP:           c.IMAP,
		Storage:        c.Storage,
		Chat:           c.Chat,
		FCM:            c.FCM,
		Notifications:  c.Notifications,
		WebSocket:      c.WebSocket,
		Queue:          c.Queue,
		Webhooks:       c.Webhooks,
		SSE:            c.SSE,
		SEO:            c.SEO,
		Cron:           c.Cron,
		CI:             c.CI,
		Security:       c.Security,
		Deployment:     c.Deployment,
		Observability:  c.Observability,
		Payment:        c.Payment,
		Registry:       c.Registry,
	}
	return mc
}

// runAllModuleValidators invokes each module's Validate() in dependency
// order: globals → enums/structs → models → middleware → rbac → auth →
// feature modules (imap/storage/chat/fcm/notifications/websocket) → ops
// (queue/webhooks/sse/ci/security/deployment/observability).
// Order matters for human-readable error output — the root-cause module
// appears before the modules that depend on it.
func runAllModuleValidators(c *Config, errs *errors.ErrorList) {
	for _, ve := range c.Project.Validate(c.modulesConfig) {
		errs.Add(ve)
	}

	for i := range c.Enums {
		e := c.Enums[i]
		for _, ve := range e.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	for i := range c.Structs {
		s := c.Structs[i]
		for _, ve := range s.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}

	for i := range c.Models {
		c.Models[i].IsUserModel = (c.Models[i].Name == c.Project.UserModelName)
		// Call Validate via the slice element address so the pointer-receiver
		// method writes ResolvedFields back to the slice element (and so
		// callers reading c.Models[i].ResolvedFields after Load() see them).
		for _, ve := range c.Models[i].Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}

	if c.Session != nil {
		for _, ve := range c.Session.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Email != nil {
		for _, ve := range c.Email.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.I18N != nil {
		for _, ve := range c.I18N.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.TemplateEngine != nil {
		for _, ve := range c.TemplateEngine.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.StaticFiles != nil {
		for _, ve := range c.StaticFiles.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	for _, ve := range c.Server.Validate(c.modulesConfig) {
		errs.Add(ve)
	}
	for _, ve := range c.Database.Validate(c.modulesConfig) {
		errs.Add(ve)
	}
	if c.Redis != nil {
		for _, ve := range c.Redis.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Swagger != nil {
		for _, ve := range c.Swagger.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Share != nil {
		for _, ve := range c.Share.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Middleware != nil {
		for _, ve := range c.Middleware.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Authentication != nil {
		for _, ve := range c.Authentication.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.RBAC != nil {
		for _, ve := range c.RBAC.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.IMAP != nil {
		for _, ve := range c.IMAP.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Storage != nil {
		for _, ve := range c.Storage.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Chat != nil {
		for _, ve := range c.Chat.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.FCM != nil {
		for _, ve := range c.FCM.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Notifications != nil {
		for _, ve := range c.Notifications.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.WebSocket != nil {
		for _, ve := range c.WebSocket.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Queue != nil {
		for _, ve := range c.Queue.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Webhooks != nil {
		for _, ve := range c.Webhooks.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.SSE != nil {
		for _, ve := range c.SSE.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.SEO != nil {
		for _, ve := range c.SEO.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Cron != nil {
		for _, ve := range c.Cron.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.CI != nil {
		for _, ve := range c.CI.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Security != nil {
		for _, ve := range c.Security.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Deployment != nil {
		for _, ve := range c.Deployment.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Observability != nil {
		for _, ve := range c.Observability.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
	if c.Payment != nil {
		for _, ve := range c.Payment.Validate(c.modulesConfig) {
			errs.Add(ve)
		}
	}
}

// Validate is the post-Load entry point. Returns nil if no hard errors,
// otherwise an error listing them. --strict callers should call
// c.ValidationErrors.AsError(true) directly instead.
func (c *Config) Validate() error {
	return c.ValidationErrors.AsError(false)
}

// StrictValidate promotes warnings to errors and returns the result.
func (c *Config) StrictValidate() error {
	return c.ValidationErrors.AsError(true)
}

// ModuleNames returns the list of top-level module names, useful for the
// CLI's --module filter and for the integration tests' "every module
// has at least one test" check.
func ModuleNames() []string {
	return []string{
		"project", "session", "email", "i18n", "template_engine", "static_files",
		"server", "features", "database", "redis", "swagger", "share",
		"authentication", "middleware", "rbac", "enums", "structs", "models",
		"imap", "storage", "chat", "fcm", "notifications", "websocket",
		"queue", "webhooks", "sse", "seo", "cron", "ci", "security", "deployment", "observability", "payment",
	}
}

// SectionTypes maps every top-level section of m.yaml to the Go type that holds it.
// The documentation generator walks these types, so the published reference always lists
// exactly the options the loader accepts.
func SectionTypes() map[string]reflect.Type {
	out := map[string]reflect.Type{}
	t := reflect.TypeOf(rawConfig{})
	for i := 0; i < t.NumField(); i++ {
		name := strings.Split(t.Field(i).Tag.Get("yaml"), ",")[0]
		if name == "" || name == "-" {
			continue
		}
		out[name] = t.Field(i).Type
	}
	return out
}
