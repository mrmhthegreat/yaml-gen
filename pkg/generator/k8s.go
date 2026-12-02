package generator

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

func defaultK8s() *modules.KubernetesDeploy {
	return &modules.KubernetesDeploy{
		Replicas:    2,
		ServiceType: "ClusterIP",
		ServicePort: 80,
		Image: &modules.K8sImage{
			Tag: "latest",
		},
		Resources: &modules.K8sResources{
			Requests: &modules.K8sResourceQuant{Memory: "128Mi", CPU: "100m"},
			Limits:   &modules.K8sResourceQuant{Memory: "512Mi", CPU: "500m"},
		},
		Security: &modules.K8sSecurity{ReadOnlyRootFS: false},
		Ingress: &modules.K8sIngress{
			ClassName:   "nginx",
			Annotations: map[string]string{},
		},
		HPA: &modules.K8sHPA{MinReplicas: 2, MaxReplicas: 10, TargetCPU: 70},
		PDB: &modules.K8sPDB{Enabled: nil}, // nil = auto
	}
}

var envNameRE = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

var secretMarkers = []string{
	"SECRET", "PASSWORD", "PASSWD", "TOKEN", "PRIVATE", "CERT",
	"KEY", "DSN", "CRED", "AUTH", "SALT",
}

// match these are treated as secrets).
var connHints = []string{
	"DATABASE", "DB_", "REDIS", "MONGO", "POSTGRES", "MYSQL", "AMQP", "RABBIT", "BROKER",
}

// EnvItem is one discovered env var name (ConfigMap or Secret).
type EnvItem struct {
	Name string
}

type K8sHealthInfo struct {
	Enabled   bool
	LivePath  string
	ReadyPath string
}

// the K8s templates reference.
type K8sAppInfo struct {
	Name       string
	Namespace  string
	Image      string
	PullPolicy string
	Port       int
	Health     K8sHealthInfo
}

// K8sContext is the per-run template context for K8s manifest generation.
type K8sContext struct {
	Config  *config.Config
	Project *modules.Project
	Paths   PathsInfo
	K8s     *modules.KubernetesDeploy
	App     K8sAppInfo
	Secrets []EnvItem
	Configs []EnvItem
}

func isK8sSecret(name string, k8s *modules.KubernetesDeploy) bool {
	if k8s != nil {
		for _, n := range k8s.ForceConfig {
			if n == name {
				return false
			}
		}
		for _, n := range k8s.ForceSecret {
			if n == name {
				return true
			}
		}
	}
	up := strings.ToUpper(name)
	markers := append([]string{}, secretMarkers...)
	if k8s != nil {
		for _, m := range k8s.SecretMarkers {
			markers = append(markers, strings.ToUpper(m))
		}
	}
	for _, m := range markers {
		if strings.Contains(up, m) {
			return true
		}
	}
	if strings.HasSuffix(up, "_URL") || strings.HasSuffix(up, "_URI") {
		for _, h := range connHints {
			if strings.Contains(up, h) {
				return true
			}
		}
	}
	return false
}

// extractEnvVars walks the entire decoded config (as YAML map) for `*_env`
// keys whose value matches an env-var name (UPPER_SNAKE_CASE). Matches the
// We re-decode the raw YAML to map[string]interface{} so we see EVERY
// `*_env` key (not just the ones surfaced on typed modules). The Go
// template walks this list and emits a ConfigMap / Secret entry per name.
func (g *Generator) extractK8sEnvVars(k8s *modules.KubernetesDeploy) (secrets, configs []EnvItem) {
	// Build a set so each env-var name appears once even if many *_env keys
	found := map[string]bool{}

	// Walk recursively.
	var walk func(node interface{})
	walk = func(node interface{}) {
		switch v := node.(type) {
		case map[string]interface{}:
			for k, val := range v {
				if strings.HasPrefix(k, "_") {
					continue
				}
				if strings.HasSuffix(strings.ToUpper(k), "_ENV") {
					if s, ok := val.(string); ok && envNameRE.MatchString(s) {
						found[s] = isK8sSecret(s, k8s)
						continue
					}
				}
				walk(val)
			}
		case []interface{}:
			for _, item := range v {
				walk(item)
			}
		}
	}

	// Re-decode the raw YAML from the config (so we see every *_env key,
	// not just the typed ones surfaced on the modules structs).
	raw := g.Config.Raw
	if raw != nil {
		walk(raw)
	}

	for name, isSec := range found {
		if isSec {
			secrets = append(secrets, EnvItem{Name: name})
		} else {
			configs = append(configs, EnvItem{Name: name})
		}
	}
	sort.Slice(secrets, func(i, j int) bool { return secrets[i].Name < secrets[j].Name })
	sort.Slice(configs, func(i, j int) bool { return configs[i].Name < configs[j].Name })
	return secrets, configs
}

// annotations, sets cert-manager.io/cluster-issuer when TLS + issuer are
// configured, and adds nginx limit-rps / limit-rpm from rate_limit.
func (g *Generator) ingressAnnotations(k8s *modules.KubernetesDeploy) map[string]string {
	ing := k8s.Ingress
	ann := map[string]string{}
	if ing != nil {
		for k, v := range ing.Annotations {
			ann[k] = v
		}
		if ing.TLS && ing.ClusterIssuer != "" {
			if _, ok := ann["cert-manager.io/cluster-issuer"]; !ok {
				ann["cert-manager.io/cluster-issuer"] = ing.ClusterIssuer
			}
		}
		// Rate limit: ingress.rate_limit overrides; otherwise reuse
		// load_balancer.rate_limit.
		raw := ing.RateLimit
		if raw == "" && g.Config.Deployment != nil && g.Config.Deployment.LoadBalancer != nil {
			raw = g.Config.Deployment.LoadBalancer.RateLimit
		}
		rl := parseK8sRateLimit(raw)
		if rl.count > 0 && ing.ClassName == "nginx" {
			key := "limit-rpm"
			if rl.unit == "s" {
				key = "limit-rps"
			}
			if _, ok := ann["nginx.ingress.kubernetes.io/"+key]; !ok {
				ann["nginx.ingress.kubernetes.io/"+key] = fmt.Sprintf("%d", rl.count)
			}
		}
	}
	return ann
}

type k8sRateLimit struct {
	count int
	unit  string // "s" | "m"
}

func parseK8sRateLimit(raw string) k8sRateLimit {
	if raw == "" {
		return k8sRateLimit{}
	}
	// e.g. "100r/s" → count=100, unit="s"
	// "100r/m" → count=100, unit="m"
	// "100" → count=100, unit="s" (default)
	parts := strings.Split(raw, "/")
	countStr := parts[0]
	// strip the trailing "r" if present (some YAMLs say "100r/s")
	countStr = strings.TrimSuffix(countStr, "r")
	countStr = strings.TrimSpace(countStr)
	n := 0
	for _, c := range countStr {
		if c < '0' || c > '9' {
			n = 0
			break
		}
		n = n*10 + int(c-'0')
	}
	unit := "s"
	if len(parts) > 1 {
		unit = strings.TrimSpace(parts[1])
		if unit == "" {
			unit = "s"
		}
	}
	return k8sRateLimit{count: n, unit: unit}
}

// _app / _k8s_secrets / _k8s_configs population. Returns nil when k8s
// is disabled.
func (g *Generator) buildK8sContext() *K8sContext {
	cfg := g.Config
	if cfg.Deployment == nil || cfg.Deployment.Kubernetes == nil {
		return nil
	}
	// Deep-merge defaults onto the user's k8s block.
	k8s := mergeK8s(defaultK8s(), cfg.Deployment.Kubernetes)
	if !k8s.Enabled {
		return nil
	}

	// the original config so internal keys never get scanned).
	secrets, configs := g.extractK8sEnvVars(k8s)

	// Resolve the _app context.
	app := buildK8sApp(cfg, k8s)

	// PDB auto-enable: when pdb.enabled is nil, enable iff min replicas >= 2.
	minPods := k8s.Replicas
	if k8s.HPA != nil && k8s.HPA.Enabled && k8s.HPA.MinReplicas > 0 {
		minPods = k8s.HPA.MinReplicas
	}
	if k8s.PDB != nil && k8s.PDB.Enabled == nil {
		t := minPods >= 2
		k8s.PDB.Enabled = &t
	}

	// Ingress annotations.
	if k8s.Ingress != nil {
		k8s.Ingress.Annotations = g.ingressAnnotations(k8s)
	}

	ctx := &K8sContext{
		Config:  cfg,
		Project: &cfg.Project,
		Paths:   g.resolvePaths(),
		K8s:     k8s,
		App:     app,
		Secrets: secrets,
		Configs: configs,
	}
	return ctx
}

// mergeK8s deep-merges the user's k8s block onto the defaults. Mirrors the
// cares about. Pointer sub-structs are merged recursively.
func mergeK8s(def, user *modules.KubernetesDeploy) *modules.KubernetesDeploy {
	if user == nil {
		return def
	}
	out := *def
	if user.Replicas != 0 {
		out.Replicas = user.Replicas
	}
	if user.ServiceType != "" {
		out.ServiceType = user.ServiceType
	}
	if user.ServicePort != 0 {
		out.ServicePort = user.ServicePort
	}
	if user.Image != nil {
		if out.Image == nil {
			out.Image = &modules.K8sImage{}
		}
		if user.Image.Repository != "" {
			out.Image.Repository = user.Image.Repository
		}
		if user.Image.Tag != "" {
			out.Image.Tag = user.Image.Tag
		}
	}
	if user.Resources != nil {
		if out.Resources == nil {
			out.Resources = &modules.K8sResources{}
		}
		if user.Resources.Requests != nil {
			if out.Resources.Requests == nil {
				out.Resources.Requests = &modules.K8sResourceQuant{}
			}
			if user.Resources.Requests.Memory != "" {
				out.Resources.Requests.Memory = user.Resources.Requests.Memory
			}
			if user.Resources.Requests.CPU != "" {
				out.Resources.Requests.CPU = user.Resources.Requests.CPU
			}
		}
		if user.Resources.Limits != nil {
			if out.Resources.Limits == nil {
				out.Resources.Limits = &modules.K8sResourceQuant{}
			}
			if user.Resources.Limits.Memory != "" {
				out.Resources.Limits.Memory = user.Resources.Limits.Memory
			}
			if user.Resources.Limits.CPU != "" {
				out.Resources.Limits.CPU = user.Resources.Limits.CPU
			}
		}
	}
	if user.Security != nil {
		if out.Security == nil {
			out.Security = &modules.K8sSecurity{}
		}
		out.Security.ReadOnlyRootFS = user.Security.ReadOnlyRootFS
	}
	if user.Ingress != nil {
		if out.Ingress == nil {
			out.Ingress = &modules.K8sIngress{}
		}
		// Only override ClassName when the user explicitly sets one
		// when the user omits class_name).
		if user.Ingress.ClassName != "" {
			out.Ingress.ClassName = user.Ingress.ClassName
		}
		out.Ingress.Enabled = user.Ingress.Enabled
		out.Ingress.Host = user.Ingress.Host
		out.Ingress.TLS = user.Ingress.TLS
		out.Ingress.ClusterIssuer = user.Ingress.ClusterIssuer
		if user.Ingress.Annotations != nil {
			out.Ingress.Annotations = user.Ingress.Annotations
		}
		out.Ingress.RateLimit = user.Ingress.RateLimit
	}
	if user.HPA != nil {
		if out.HPA == nil {
			out.HPA = &modules.K8sHPA{}
		}
		out.HPA.Enabled = user.HPA.Enabled
		if user.HPA.MinReplicas != 0 {
			out.HPA.MinReplicas = user.HPA.MinReplicas
		}
		if user.HPA.MaxReplicas != 0 {
			out.HPA.MaxReplicas = user.HPA.MaxReplicas
		}
		if user.HPA.TargetCPU != 0 {
			out.HPA.TargetCPU = user.HPA.TargetCPU
		}
	}
	if user.PDB != nil {
		out.PDB = user.PDB
	}
	out.ForceConfig = user.ForceConfig
	out.ForceSecret = user.ForceSecret
	out.SecretMarkers = user.SecretMarkers
	out.Enabled = user.Enabled
	return &out
}

// the K8s templates reference: name / namespace / image / pull_policy /
// port / health).
func buildK8sApp(cfg *config.Config, k8s *modules.KubernetesDeploy) K8sAppInfo {
	proj := &cfg.Project
	// name = last segment of project.module, lowercased.
	name := proj.Module
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name = strings.ToLower(name)
	namespace := name
	// image = repository:tag (or just tag if no repo). When the user
	// doesn't configure image.repository, default to "<name>:<tag>".
	image := ""
	repo := ""
	tag := "latest"
	if k8s.Image != nil {
		if k8s.Image.Repository != "" {
			repo = k8s.Image.Repository
		}
		if k8s.Image.Tag != "" {
			tag = k8s.Image.Tag
		}
	}
	if repo != "" {
		image = repo + ":" + tag
	} else {
		image = name + ":" + tag
	}
	// pull_policy = Always when tag == "latest", else IfNotPresent.
	pullPolicy := "IfNotPresent"
	if tag == "latest" {
		pullPolicy = "Always"
	}
	// port — the container port the app listens on. From server.port or
	// docker.port (defaults to 3000).
	port := 3000
	if cfg.Server.Port != "" {
		if n := atoi(cfg.Server.Port); n > 0 {
			port = n
		}
	}
	if cfg.Server.DefaultPort != "" {
		if n := atoi(cfg.Server.DefaultPort); n > 0 {
			port = n
		}
	}
	if cfg.Deployment != nil && cfg.Deployment.Docker != nil && cfg.Deployment.Docker.Port > 0 {
		port = cfg.Deployment.Docker.Port
	}
	// health — observability.health (live + ready paths).
	health := K8sHealthInfo{
		Enabled:   true,
		LivePath:  "/health",
		ReadyPath: "/health",
	}
	if cfg.Observability != nil && cfg.Observability.Health != nil {
		health.Enabled = cfg.Observability.Health.Enabled
		if cfg.Observability.Health.LivePath != "" {
			health.LivePath = cfg.Observability.Health.LivePath
		}
		if cfg.Observability.Health.ReadyPath != "" {
			health.ReadyPath = cfg.Observability.Health.ReadyPath
		}
	}
	return K8sAppInfo{
		Name:       name,
		Namespace:  namespace,
		Image:      image,
		PullPolicy: pullPolicy,
		Port:       port,
		Health:     health,
	}
}

// GenerateK8s emits the K8s manifests when deployment.kubernetes.enabled is
// true. Skips (returns nil) when disabled or absent.
func (g *Generator) GenerateK8s() error {
	ctx := g.buildK8sContext()
	if ctx == nil {
		return nil
	}

	// k8s manifests go to <output>/<project.dir>/k8s/ (or top-level /k8s/
	// when project.dir is unset).
	// dir := ctx.Project.Dir
	// prefix := ""
	// if dir != "" {
	// 	prefix = dir + "/"
	// }
	out := "infra/k8s"

	// Always emit namespace, configmap, secret, deployment, service, kustomization.
	if err := g.RenderTo("deploy/k8s/namespace.yaml", out+"/00-namespace.yaml", ctx); err != nil {
		return err
	}
	if err := g.RenderTo("deploy/k8s/configmap.yaml", out+"/01-configmap.yaml", ctx); err != nil {
		return err
	}
	if err := g.RenderTo("deploy/k8s/secret.yaml", out+"/02-secret.yaml", ctx); err != nil {
		return err
	}
	if err := g.RenderTo("deploy/k8s/deployment.yaml", out+"/03-deployment.yaml", ctx); err != nil {
		return err
	}
	if err := g.RenderTo("deploy/k8s/service.yaml", out+"/04-service.yaml", ctx); err != nil {
		return err
	}

	// Ingress (when enabled).
	if ctx.K8s.Ingress != nil && ctx.K8s.Ingress.Enabled {
		if err := g.RenderTo("deploy/k8s/ingress.yaml", out+"/05-ingress.yaml", ctx); err != nil {
			return err
		}
	}

	// HPA (when enabled).
	if ctx.K8s.HPA != nil && ctx.K8s.HPA.Enabled {
		if err := g.RenderTo("deploy/k8s/hpa.yaml", out+"/06-hpa.yaml", ctx); err != nil {
			return err
		}
	}

	// PDB (when enabled — auto-on when replicas >= 2).
	if ctx.K8s.PDB != nil && ctx.K8s.PDB.Enabled != nil && *ctx.K8s.PDB.Enabled {
		if err := g.RenderTo("deploy/k8s/pdb.yaml", out+"/07-pdb.yaml", ctx); err != nil {
			return err
		}
	}

	// Kustomization (always — references whatever was emitted above).
	if err := g.RenderTo("deploy/k8s/kustomization.yaml", out+"/kustomization.yaml", ctx); err != nil {
		return err
	}

	return nil
}
