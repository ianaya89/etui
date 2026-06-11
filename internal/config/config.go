package config

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config holds connection settings, resolved from defaults < file < env < flags.
type Config struct {
	Endpoints   []string      `yaml:"endpoints"`
	DialTimeout time.Duration `yaml:"dial_timeout"`
	Username    string        `yaml:"username"`
	Password    string        `yaml:"password"`
	CACert      string        `yaml:"cacert"`
	Cert        string        `yaml:"cert"`
	Key         string        `yaml:"key"`
	InsecureTLS bool          `yaml:"insecure_skip_verify"`
}

// fileConfig mirrors Config but uses pointers so we can tell "unset" from "zero".
type fileConfig struct {
	Endpoints   []string `yaml:"endpoints"`
	DialTimeout string   `yaml:"dial_timeout"`
	Username    *string  `yaml:"username"`
	Password    *string  `yaml:"password"`
	CACert      *string  `yaml:"cacert"`
	Cert        *string  `yaml:"cert"`
	Key         *string  `yaml:"key"`
	InsecureTLS *bool    `yaml:"insecure_skip_verify"`
}

func defaults() Config {
	return Config{
		Endpoints:   []string{"127.0.0.1:2379"},
		DialTimeout: 5 * time.Second,
	}
}

// Load resolves config from the precedence chain. args is os.Args[1:].
func Load(args []string) (Config, error) {
	cfg := defaults()

	fs := flag.NewFlagSet("etui", flag.ContinueOnError)
	var (
		endpoints   = fs.String("endpoints", "", "comma-separated etcd endpoints")
		configPath  = fs.String("config", "", "path to YAML config file")
		dialTimeout = fs.Duration("dial-timeout", 0, "dial timeout (e.g. 5s)")
		username    = fs.String("user", "", "username (or user:password)")
		password    = fs.String("password", "", "password")
		cacert      = fs.String("cacert", "", "CA certificate file")
		cert        = fs.String("cert", "", "client certificate file")
		key         = fs.String("key", "", "client key file")
		insecure    = fs.Bool("insecure-skip-tls-verify", false, "skip TLS verification")
	)
	if err := fs.Parse(args); err != nil {
		return cfg, err
	}

	// 1. File (lowest above defaults). Explicit --config, else $ETCDTL_CONFIG.
	path := *configPath
	if path == "" {
		path = os.Getenv("ETCDTL_CONFIG")
	}
	if path != "" {
		if err := applyFile(&cfg, path); err != nil {
			return cfg, err
		}
	}

	// 2. Env (etcdctl-compatible names).
	applyEnv(&cfg)

	// 3. Flags (highest). Only override when the flag was actually set.
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if set["endpoints"] {
		cfg.Endpoints = splitEndpoints(*endpoints)
	}
	if set["dial-timeout"] {
		cfg.DialTimeout = *dialTimeout
	}
	if set["user"] {
		u, p := splitUser(*username)
		cfg.Username = u
		if p != "" {
			cfg.Password = p
		}
	}
	if set["password"] {
		cfg.Password = *password
	}
	if set["cacert"] {
		cfg.CACert = *cacert
	}
	if set["cert"] {
		cfg.Cert = *cert
	}
	if set["key"] {
		cfg.Key = *key
	}
	if set["insecure-skip-tls-verify"] {
		cfg.InsecureTLS = *insecure
	}

	if len(cfg.Endpoints) == 0 {
		return cfg, fmt.Errorf("no endpoints configured")
	}
	return cfg, nil
}

func applyFile(cfg *Config, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config %s: %w", path, err)
	}
	var fc fileConfig
	if err := yaml.Unmarshal(data, &fc); err != nil {
		return fmt.Errorf("parse config %s: %w", path, err)
	}
	if len(fc.Endpoints) > 0 {
		cfg.Endpoints = fc.Endpoints
	}
	if fc.DialTimeout != "" {
		d, err := time.ParseDuration(fc.DialTimeout)
		if err != nil {
			return fmt.Errorf("config dial_timeout: %w", err)
		}
		cfg.DialTimeout = d
	}
	if fc.Username != nil {
		cfg.Username = *fc.Username
	}
	if fc.Password != nil {
		cfg.Password = *fc.Password
	}
	if fc.CACert != nil {
		cfg.CACert = *fc.CACert
	}
	if fc.Cert != nil {
		cfg.Cert = *fc.Cert
	}
	if fc.Key != nil {
		cfg.Key = *fc.Key
	}
	if fc.InsecureTLS != nil {
		cfg.InsecureTLS = *fc.InsecureTLS
	}
	return nil
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("ETCDCTL_ENDPOINTS"); v != "" {
		cfg.Endpoints = splitEndpoints(v)
	}
	if v := os.Getenv("ETCDCTL_DIAL_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.DialTimeout = d
		}
	}
	if v := os.Getenv("ETCDCTL_USER"); v != "" {
		u, p := splitUser(v)
		cfg.Username = u
		if p != "" {
			cfg.Password = p
		}
	}
	if v := os.Getenv("ETCDCTL_PASSWORD"); v != "" {
		cfg.Password = v
	}
	if v := os.Getenv("ETCDCTL_CACERT"); v != "" {
		cfg.CACert = v
	}
	if v := os.Getenv("ETCDCTL_CERT"); v != "" {
		cfg.Cert = v
	}
	if v := os.Getenv("ETCDCTL_KEY"); v != "" {
		cfg.Key = v
	}
	if v := os.Getenv("ETCDCTL_INSECURE_SKIP_TLS_VERIFY"); v == "true" || v == "1" {
		cfg.InsecureTLS = true
	}
}

// TLSEnabled reports whether any TLS material was configured.
func (c Config) TLSEnabled() bool {
	return c.CACert != "" || c.Cert != "" || c.Key != "" || c.InsecureTLS
}

func splitEndpoints(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// splitUser parses an etcdctl-style "user:password" pair.
func splitUser(s string) (user, pass string) {
	if i := strings.IndexByte(s, ':'); i >= 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}
