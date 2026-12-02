package modules

import (
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/errors"
)

// SEO — site-wide and per-page search/social metadata.
//
// Generates html/templates/seo/seo.html: a `ui/seo` component (title, description,
// canonical, robots, Open Graph, Twitter card, JSON-LD) plus one `seo/<page>`
// template per page. Pages include `{{template "seo/signin" .}}` in <head>.
type SEO struct {
	Enabled            bool               `yaml:"enabled"`
	SiteName           string             `yaml:"site_name,omitempty"`
	BaseURL            string             `yaml:"base_url,omitempty"`
	DefaultTitle       string             `yaml:"default_title,omitempty"`
	TitleTemplate      string             `yaml:"title_template,omitempty"` // e.g. "%s | My App"
	DefaultDescription string             `yaml:"default_description,omitempty"`
	DefaultImage       string             `yaml:"default_image,omitempty"`
	Locale             string             `yaml:"locale,omitempty"`
	TwitterHandle      string             `yaml:"twitter_handle,omitempty"`
	ThemeColor         string             `yaml:"theme_color,omitempty"`
	Robots             string             `yaml:"robots,omitempty"`
	Organization       *SEOOrganization   `yaml:"organization,omitempty"`
	Pages              map[string]SEOPage `yaml:"pages,omitempty"`
}

// SEOOrganization feeds the JSON-LD Organization block.
type SEOOrganization struct {
	Name   string   `yaml:"name,omitempty"`
	URL    string   `yaml:"url,omitempty"`
	Logo   string   `yaml:"logo,omitempty"`
	SameAs []string `yaml:"same_as,omitempty"`
}

// SEOPage overrides the site defaults for one page key.
type SEOPage struct {
	Title       string `yaml:"title,omitempty"`
	Description string `yaml:"description,omitempty"`
	Image       string `yaml:"image,omitempty"`
	Robots      string `yaml:"robots,omitempty"`
	Path        string `yaml:"path,omitempty"` // canonical path, e.g. /pricing
}

var robotsTokens = map[string]bool{
	"index": true, "noindex": true, "follow": true, "nofollow": true, "none": true,
	"all": true, "noarchive": true, "nosnippet": true, "noimageindex": true,
}

func validRobots(v string) bool {
	if strings.TrimSpace(v) == "" {
		return true
	}
	for _, t := range strings.Split(v, ",") {
		if !robotsTokens[strings.ToLower(strings.TrimSpace(t))] {
			return false
		}
	}
	return true
}

// Validate — URL shape, robots tokens and recommended length limits.
func (s *SEO) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	add := func(sev errors.Severity, path, code, msg string) {
		out = append(out, ValidationError{Severity: sev, Module: "seo", Path: path, Code: code, Message: msg})
	}
	if !s.Enabled {
		return out
	}
	if s.BaseURL != "" && !strings.HasPrefix(s.BaseURL, "http://") && !strings.HasPrefix(s.BaseURL, "https://") {
		add(SeverityError, "seo.base_url", "seo.base_url_invalid", "seo.base_url must start with http:// or https://.")
	}
	if s.BaseURL == "" {
		add(SeverityWarning, "seo.base_url", "seo.base_url_missing", "seo.base_url is empty — canonical and og:url tags are skipped.")
	}
	if s.TitleTemplate != "" && strings.Count(s.TitleTemplate, "%s") != 1 {
		add(SeverityError, "seo.title_template", "seo.title_template_invalid", `seo.title_template must contain exactly one "%s", e.g. "%s | My App".`)
	}
	if !validRobots(s.Robots) {
		add(SeverityError, "seo.robots", "seo.robots_invalid", "seo.robots contains an unknown directive (use index, noindex, follow, nofollow, noarchive, nosnippet, noimageindex, none, all).")
	}
	if s.TwitterHandle != "" && !strings.HasPrefix(s.TwitterHandle, "@") {
		add(SeverityWarning, "seo.twitter_handle", "seo.twitter_handle_format", `seo.twitter_handle should start with "@".`)
	}
	if len([]rune(s.DefaultDescription)) > 160 {
		add(SeverityWarning, "seo.default_description", "seo.description_long", "Descriptions over 160 characters are truncated by search engines.")
	}
	if len([]rune(s.DefaultTitle)) > 60 {
		add(SeverityWarning, "seo.default_title", "seo.title_long", "Titles over 60 characters are truncated by search engines.")
	}
	for name, p := range s.Pages {
		base := "seo.pages." + name
		if !validRobots(p.Robots) {
			add(SeverityError, base+".robots", "seo.robots_invalid", "unknown robots directive.")
		}
		if len([]rune(p.Description)) > 160 {
			add(SeverityWarning, base+".description", "seo.description_long", "Descriptions over 160 characters are truncated by search engines.")
		}
		if len([]rune(p.Title)) > 60 {
			add(SeverityWarning, base+".title", "seo.title_long", "Titles over 60 characters are truncated by search engines.")
		}
	}
	return out
}
