package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/dawgnation1986/toolbox/internal/auth"
)

const (
	DefaultListen = "0.0.0.0"
	DefaultPort   = 8848
	DefaultUser   = "admin"
)

type Panel struct {
	Enabled      bool   `json:"enabled"`
	Listen       string `json:"listen"`
	Port         int    `json:"port"`
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
	SessionKey   string `json:"session_key"`
	TLSCert      string `json:"tls_cert,omitempty"`
	TLSKey       string `json:"tls_key,omitempty"`
}

type Config struct {
	Panel Panel `json:"panel"`
}

func Path() string {
	if p := os.Getenv("TOOLBOX_CONFIG"); p != "" {
		return p
	}
	if os.Geteuid() == 0 {
		return "/etc/toolbox/config.json"
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ".toolbox.json"
	}
	return filepath.Join(home, ".config", "toolbox", "config.json")
}

func Default() Config {
	return Config{Panel: Panel{
		Listen:   DefaultListen,
		Port:     DefaultPort,
		Username: DefaultUser,
	}}
}

func Load(path string) (Config, error) {
	cfg := Default()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return cfg, fmt.Errorf("配置文件格式错误: %w", err)
	}
	if cfg.Panel.Listen == "" {
		cfg.Panel.Listen = DefaultListen
	}
	if cfg.Panel.Port == 0 {
		cfg.Panel.Port = DefaultPort
	}
	if cfg.Panel.Username == "" {
		cfg.Panel.Username = DefaultUser
	}
	return cfg, nil
}

func Save(path string, cfg Config) error {
	if cfg.Panel.SessionKey == "" {
		key, err := auth.RandomHex(32)
		if err != nil {
			return err
		}
		cfg.Panel.SessionKey = key
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
