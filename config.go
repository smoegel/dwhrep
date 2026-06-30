package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type DBConfig struct {
	Username     string `json:"username"`
	Password     string `json:"password"`
	TNS          string `json:"tns"`
	Timeout      int    `json:"timeout"`
	QueryTimeout int    `json:"query_timeout"`
	MaxOpenConns int    `json:"max_open_conns"`
	MaxIdleConns int    `json:"max_idle_conns"`
	ConnMaxLifetime int `json:"conn_max_lifetime_sec"`
	ConnMaxIdleTime int `json:"conn_max_idle_time_sec"`
}

type ServerConfig struct {
	Listen string `json:"listen"`
	Port   int    `json:"port"`
}

type LoggingConfig struct {
	Level string `json:"level"`
	File  string `json:"file"`
	LogSQL bool  `json:"log_sql"`
}

type Config struct {
	Database DBConfig     `json:"database"`
	Server   ServerConfig `json:"server"`
	Logging  LoggingConfig `json:"logging"`
}

func DefaultConfig() *Config {
	return &Config{
		Database: DBConfig{
			Timeout:         5,
			QueryTimeout:    300,
			MaxOpenConns:    1,
			MaxIdleConns:    1,
			ConnMaxLifetime: 600,
			ConnMaxIdleTime: 300,
		},
		Server: ServerConfig{
			Listen: "127.0.0.1",
			Port:   8080,
		},
		Logging: LoggingConfig{
			Level: "info",
			File:  "",
			LogSQL: false,
		},
	}
}

func LoadConfig(path string) (*Config, error) {
	cfg := DefaultConfig()

	if path == "" {
		path = os.Getenv("DWHREP_CONFIG")
	}

	if path == "" {
		path = "config.json"
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		exe, err := os.Executable()
		if err == nil {
			alt := filepath.Join(filepath.Dir(exe), "config.json")
			if _, err := os.Stat(alt); err == nil {
				path = alt
			}
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read config %s: %w", path, err)
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("cannot parse config %s: %w", path, err)
	}

	return cfg, nil
}
