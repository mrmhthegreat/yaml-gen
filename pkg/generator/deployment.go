package generator

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// Dockerfile, docker-compose and load-balancer (nginx / traefik) configs.

var supportedLB = map[string]bool{"nginx": true, "traefik": true, "cloudflare": true}

type DeploymentContext struct {
	Config     *config.Config
	Project    *modules.Project
	Paths      PathsInfo
	Deployment *modules.Deployment

	// ── Docker config ──
	GoVersion     string
	AlpineVersion string
	MainPackage   string
	ConfigFile    string
	MultiStage    bool
	CopyDirs      []string

	// ── Compose config ──
	Port     int
	Host     string
	Postgres bool
	Redis    bool
	MinIO    bool
	DBName   string

	// ── Load balancer ──
	LBEnabled bool
	LBType    string
	SSL       bool
	AcmeEmail string

	// ── Rate limit ──
	RLRaw    string
	RLCount  int
	RLPeriod string
	RLBurst  int

	// ── Health ──
	HealthEnabled bool
	HealthPath    string

	// ── Metrics ──
	MetricsEnabled bool
	MetricsPort    int
}

func (g *Generator) buildDeploymentContext() *DeploymentContext {
	cfg := g.Config
	dep := cfg.Deployment
	if dep == nil {
		dep = &modules.Deployment{}
	}

	ctx := &DeploymentContext{
		Config:        cfg,
		Project:       &cfg.Project,
		Paths:         g.resolvePaths(),
		Deployment:    dep,
		GoVersion:     "1.23",
		AlpineVersion: "3.19",
		MainPackage:   "./cmd/server",
		ConfigFile:    "config.yaml",
		Port:          3000,
		Host:          "localhost",
		DBName:        "appdb",
		CopyDirs:      []string{},
		HealthPath:    "/health",
		MetricsPort:   9090,
	}

	// Server port
	if cfg.Server.Port != "" {
		ctx.Port = parseIntSafe(cfg.Server.Port, 3000)
	}
	if cfg.Server.DefaultPort != "" {
		ctx.Port = parseIntSafe(cfg.Server.DefaultPort, 3000)
	}

	// Docker config
	if dep.Docker != nil {
		ctx.MultiStage = dep.Docker.MultiStage
		if dep.Docker.Port > 0 {
			ctx.Port = dep.Docker.Port
		}
	}

	// Load balancer
	if dep.LoadBalancer != nil {
		lb := dep.LoadBalancer
		ctx.LBEnabled = lb.Type != ""
		ctx.LBType = lb.Type
		ctx.SSL = lb.SSL
		ctx.RLRaw = lb.RateLimit
		ctx.AcmeEmail = "admin@" + ctx.Host
	}

	// Host from Kubernetes ingress or LB
	if dep.Kubernetes != nil && dep.Kubernetes.Ingress != nil && dep.Kubernetes.Ingress.Host != "" {
		ctx.Host = dep.Kubernetes.Ingress.Host
	}

	// Compose services
	ctx.Postgres = cfg.Database.Driver == "postgres"
	ctx.Redis = cfg.Redis != nil && cfg.Redis.Enabled
	ctx.MinIO = false // storage S3/MinIO detection would go here

	// DB name
	if cfg.Database.NameEnv != "" {
		ctx.DBName = "appdb" // env var name, not the actual value
	}

	// Health
	ctx.HealthEnabled = true // always on by default
	// HealthCheckPath not in Server struct — use default "/health"

	// Metrics
	if cfg.Observability != nil && cfg.Observability.Enabled && cfg.Observability.Metrics != nil {
		ctx.MetricsEnabled = cfg.Observability.Metrics.Enabled
	}

	// Parse rate limit
	if ctx.RLRaw != "" {
		parts := strings.Split(ctx.RLRaw, " ")
		if len(parts) >= 2 {
			ctx.RLCount = parseIntSafe(parts[0], 100)
			ctx.RLPeriod = parts[1]
			ctx.RLBurst = ctx.RLCount / 10
			if ctx.RLBurst < 5 {
				ctx.RLBurst = 5
			}
		}
	}

	return ctx
}

func parseIntSafe(s string, dflt int) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return dflt
		}
		n = n*10 + int(c-'0')
	}
	if n == 0 {
		return dflt
	}
	return n
}

func (g *Generator) GenerateDeployment() error {
	ctx := g.buildDeploymentContext()
	if ctx == nil {
		return nil
	}

	dep := ctx.Deployment
	if dep == nil {
		dep = &modules.Deployment{}
	}

	// Dockerfile — always on by default
	if true {
		if err := g.RenderTo("deploy/deployment/Dockerfile", "infra/docker/Dockerfile", ctx); err != nil {
			return err
		}
	}

	// Docker Compose: on by default when a load balancer is configured
	dcEnabled := ctx.LBEnabled
	if dep.Docker != nil {
		// check for docker_compose enabled field — but we don't have a separate struct
		// so default: on when LB is on, off otherwise
	}
	if dcEnabled {
		if err := g.RenderTo("deploy/deployment/docker-compose.yml", "infra/docker/docker-compose.yml", ctx); err != nil {
			return err
		}
	}

	// Load balancer
	if ctx.LBEnabled {
		switch ctx.LBType {
		case "nginx":
			if err := g.RenderTo("deploy/deployment/nginx.conf", "infra/deploy/nginx.conf", ctx); err != nil {
				return err
			}
			if ctx.SSL {
				fmt.Printf("  ℹ️  nginx ssl=true: place cert.pem and key.pem in deploy/ssl/\n")
			}
		case "traefik":
			if ctx.SSL && ctx.Host == "localhost" {
				return fmt.Errorf("traefik + ssl needs a real host: set load_balancer.host (or kubernetes.ingress.host); Let's Encrypt cannot issue for 'localhost'")
			}
			if err := g.RenderTo("deploy/deployment/traefik.yaml", "infra/deploy/traefik.yaml", ctx); err != nil {
				return err
			}
			if err := g.RenderTo("deploy/deployment/traefik-dynamic.yaml", "infra/deploy/traefik-dynamic.yaml", ctx); err != nil {
				return err
			}
		case "cloudflare":
			fmt.Println("  ℹ️  load_balancer.type=cloudflare is configured in the Cloudflare dashboard/Terraform; no local files generated")
		default:
			return fmt.Errorf("unknown load_balancer.type %q (supported: nginx, traefik, cloudflare)", ctx.LBType)
		}
	}

	return nil
}
