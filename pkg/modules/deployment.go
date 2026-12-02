package modules

import (
	"fmt"
)

// Deployment — Docker / Kubernetes / load balancer.
type Deployment struct {
	Docker       *DockerDeploy       `yaml:"docker,omitempty"`
	Kubernetes   *KubernetesDeploy   `yaml:"kubernetes,omitempty"`
	LoadBalancer *LoadBalancerDeploy `yaml:"load_balancer,omitempty"`
}

// DockerDeploy — Docker config.
type DockerDeploy struct {
	MultiStage bool `yaml:"multi_stage,omitempty"`
	Port       int  `yaml:"port,omitempty"`
}

// KubernetesDeploy — K8s deployment config.
// does.
type KubernetesDeploy struct {
	Enabled     bool          `yaml:"enabled,omitempty"`
	Replicas    int           `yaml:"replicas,omitempty"`
	ServiceType string        `yaml:"service_type,omitempty"`
	ServicePort int           `yaml:"service_port,omitempty"`
	Image       *K8sImage     `yaml:"image,omitempty"`
	Resources   *K8sResources `yaml:"resources,omitempty"`
	Security    *K8sSecurity  `yaml:"security,omitempty"`
	Ingress     *K8sIngress   `yaml:"ingress,omitempty"`
	HPA         *K8sHPA       `yaml:"hpa,omitempty"`
	PDB         *K8sPDB       `yaml:"pdb,omitempty"`

	// Force-classification overrides — when scanning the YAML for *_env keys
	// (env var names), the generator classifies each as secret or config
	// based on the SECRET_MARKERS list (PASSWORD, TOKEN, ...). These two
	// slices let the user pin specific names either way.
	ForceConfig   []string `yaml:"force_config,omitempty"`
	ForceSecret   []string `yaml:"force_secret,omitempty"`
	SecretMarkers []string `yaml:"secret_markers,omitempty"`
}

// K8sImage — container image repo + tag.
type K8sImage struct {
	Repository string `yaml:"repository,omitempty"`
	Tag        string `yaml:"tag,omitempty"`
}

// K8sResources — pod resource requests + limits.
type K8sResources struct {
	Requests *K8sResourceQuant `yaml:"requests,omitempty"`
	Limits   *K8sResourceQuant `yaml:"limits,omitempty"`
}

// K8sResourceQuant — one (memory, cpu) pair.
type K8sResourceQuant struct {
	Memory string `yaml:"memory,omitempty"`
	CPU    string `yaml:"cpu,omitempty"`
}

// K8sSecurity — pod security context.
type K8sSecurity struct {
	ReadOnlyRootFS bool `yaml:"read_only_root_fs,omitempty"`
}

// K8sIngress — ingress config.
type K8sIngress struct {
	Enabled       bool              `yaml:"enabled,omitempty"`
	Host          string            `yaml:"host,omitempty"`
	TLS           bool              `yaml:"tls,omitempty"`
	ClassName     string            `yaml:"class_name,omitempty"`
	ClusterIssuer string            `yaml:"cluster_issuer,omitempty"`
	Annotations   map[string]string `yaml:"annotations,omitempty"`
	RateLimit     string            `yaml:"rate_limit,omitempty"`
}

// K8sHPA — HorizontalPodAutoscaler.
type K8sHPA struct {
	Enabled     bool `yaml:"enabled,omitempty"`
	MinReplicas int  `yaml:"min_replicas,omitempty"`
	MaxReplicas int  `yaml:"max_replicas,omitempty"`
	TargetCPU   int  `yaml:"target_cpu,omitempty"`
}

// K8sPDB — PodDisruptionBudget. Enabled is a *bool so the YAML-absent
// state is distinguishable from `enabled: false`; the generator's
// auto-enable rule treats absent (nil) as "auto (on when >= 2 replicas)".
type K8sPDB struct {
	Enabled *bool `yaml:"enabled,omitempty"`
}

// LoadBalancerDeploy — LB config.
type LoadBalancerDeploy struct {
	Type      string `yaml:"type,omitempty"` // nginx | traefik | cloudflare
	RateLimit string `yaml:"rate_limit,omitempty"`
	SSL       bool   `yaml:"ssl,omitempty"`
}

// Validate — HPA max_replicas must be > min_replicas, ingress.host required
// when ingress is enabled.
func (d *Deployment) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if d.Kubernetes != nil && d.Kubernetes.Enabled {
		k := d.Kubernetes
		if k.HPA != nil && k.HPA.Enabled {
			if k.HPA.MinReplicas >= k.HPA.MaxReplicas {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "deployment",
					Path:     "deployment.kubernetes.hpa",
					Code:     "hpa.bad_replicas",
					Message:  fmt.Sprintf("hpa.max_replicas (%d) must be > hpa.min_replicas (%d).", k.HPA.MaxReplicas, k.HPA.MinReplicas),
				})
			}
		}
		if k.Ingress != nil && k.Ingress.Enabled && k.Ingress.Host == "" {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "deployment",
				Path:     "deployment.kubernetes.ingress",
				Code:     "ingress.host_required",
				Message:  "deployment.kubernetes.ingress.host is required when ingress is enabled.",
			})
		}
	}
	return out
}
