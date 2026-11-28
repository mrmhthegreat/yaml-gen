package modules

// Security — full security scanning config.
type Security struct {
        SecretsScanning      bool         `yaml:"secrets_scanning,omitempty"`
        DependencyScanning    bool         `yaml:"dependency_scanning,omitempty"`
        SQLInjectionTests    bool         `yaml:"sql_injection_tests,omitempty"`
        Scanning             *Scanning     `yaml:"scanning,omitempty"`
}

// Scanning — composed scanning config (when enabled, replaces the
// standalone steps above).
type Scanning struct {
        Enabled   bool             `yaml:"enabled"`
        SCA       *ScanningDomain    `yaml:"sca,omitempty"`
        SAST      *ScanningDomain    `yaml:"sast,omitempty"`
        Secrets   *SecretsScanning   `yaml:"secrets,omitempty"`
        Container *ScanningDomain    `yaml:"container,omitempty"`
        IAC       *ScanningDomain    `yaml:"iac,omitempty"`
        Licenses  *Licenses          `yaml:"licenses,omitempty"`
        SBOM      *SBOM              `yaml:"sbom,omitempty"`
        Coverage  *Coverage          `yaml:"coverage,omitempty"`
        SonarQube *SonarQube         `yaml:"sonarqube,omitempty"`
}

// ScanningDomain — generic config for a scanning domain (SCA, SAST, ...).
type ScanningDomain struct {
        Enabled            bool     `yaml:"enabled"`
        Tools              []string `yaml:"tools,omitempty"`
        SeverityThreshold  string   `yaml:"severity_threshold,omitempty"`
}

// SecretsScanning — secret detection config.
type SecretsScanning struct {
        Enabled     bool     `yaml:"enabled"`
        Tools       []string `yaml:"tools,omitempty"`
        FailOnFind  bool     `yaml:"fail_on_find,omitempty"`
}

// Licenses — allowed/forbidden licenses.
type Licenses struct {
        Enabled   bool     `yaml:"enabled"`
        Allowed   []string `yaml:"allowed,omitempty"`
        Forbidden []string `yaml:"forbidden,omitempty"`
}

// SBOM — software bill of materials.
type SBOM struct {
        Enabled bool     `yaml:"enabled"`
        Format  string   `yaml:"format,omitempty"`   // cyclonedx-json | spdx-json
        Tools   []string `yaml:"tools,omitempty"`
}

// Coverage — code coverage gate.
type Coverage struct {
        Enabled  bool `yaml:"enabled"`
        Minimum  int  `yaml:"minimum,omitempty"`
}

// SonarQube — SonarQube quality gate.
type SonarQube struct {
        Enabled   bool   `yaml:"enabled"`
        HostEnv   string `yaml:"host_env,omitempty"`
        TokenEnv  string `yaml:"token_env,omitempty"`
}

// Validate — when scanning.enabled, secrets.fail_on_find is recommended.
func (s *Security) Validate(_ *Config) []ValidationError {
        var out []ValidationError
        if s.Scanning != nil && s.Scanning.Enabled {
                if s.Scanning.Secrets != nil && s.Scanning.Secrets.Enabled && !s.Scanning.Secrets.FailOnFind {
                        out = append(out, ValidationError{
                                Severity: SeverityWarning,
                                Module:   "security",
                                Path:     "security.scanning.secrets.fail_on_find",
                                Code:     "secrets.no_fail_on_find",
                                Message:  "secrets scanning is enabled but fail_on_find is false — leaks will not fail CI.",
                        })
                }
                if s.Scanning.Coverage != nil && s.Scanning.Coverage.Enabled && s.Scanning.Coverage.Minimum == 0 {
                        out = append(out, ValidationError{
                                Severity: SeverityWarning,
                                Module:   "security",
                                Path:     "security.scanning.coverage.minimum",
                                Code:     "coverage.no_minimum",
                                Message:  "coverage gate is enabled but minimum is 0 — no gate enforced.",
                        })
                }
        }
        return out
}
