package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	HTTPAddr, CoreAddr, CoreListenAddr, CoreHealthAddr string
	DatabaseURL, RedisURL, Origin, Secret, OperatorKey string
	MediaDir, WebDir                                   string
	Demo                                               bool
	TrustLoopbackPublished                             bool
}

func Load() Config {
	return Config{HTTPAddr: env("HTTP_ADDR", ":8080"), CoreAddr: env("CORE_ADDR", "localhost:9090"), CoreListenAddr: env("CORE_LISTEN_ADDR", ":9090"), CoreHealthAddr: env("CORE_HEALTH_ADDR", ":9091"), DatabaseURL: os.Getenv("DATABASE_URL"), RedisURL: env("REDIS_URL", "redis://localhost:6379/0"), Origin: env("APP_ORIGIN", "http://localhost:8080"), Secret: os.Getenv("SECRET"), OperatorKey: os.Getenv("OPERATOR_KEY"), MediaDir: env("MEDIA_DIR", "media/generated"), WebDir: env("WEB_DIR", "apps/web/dist"), Demo: os.Getenv("DEMO_MODE") == "true", TrustLoopbackPublished: os.Getenv("DEMO_LOOPBACK_PUBLISHED") == "true"}
}
func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
func (c Config) Validate(service string) error {
	if c.TrustLoopbackPublished && !c.Demo {
		return errors.New("DEMO_LOOPBACK_PUBLISHED requires demo mode and loopback-only port publication")
	}
	if len(c.Secret) < 32 {
		return errors.New("SECRET must contain at least 32 bytes")
	}
	origin, err := url.Parse(c.Origin)
	if err != nil || origin.Host == "" || (origin.Scheme != "http" && origin.Scheme != "https") || origin.Path != "" || origin.RawQuery != "" || origin.User != nil {
		return errors.New("APP_ORIGIN must be an exact HTTP origin")
	}
	if c.Demo && !LoopbackHost(origin.Hostname()) {
		return errors.New("demo origin must be loopback")
	}
	if !c.Demo && origin.Scheme != "https" {
		return errors.New("non-demo origin must use HTTPS")
	}
	if service == "core" {
		u, e := url.Parse(c.DatabaseURL)
		if e != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
			return errors.New("DATABASE_URL must identify PostgreSQL")
		}
		if c.Demo && c.OperatorKey == "" {
			return errors.New("OPERATOR_KEY is required in demo mode")
		}
	}
	if service == "gateway" && c.CoreAddr == "" {
		return fmt.Errorf("CORE_ADDR is required")
	}
	return nil
}
func LoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
