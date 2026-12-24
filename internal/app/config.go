package app

import (
	"fmt"
	"net"
	"net/url"
	"strconv"

	"github.com/caarlos0/env"
)

type Config struct {
	Database PostgresConfig
	Logger   LoggerConfig
	Server   ServerConfig
	Access   AccessConfig
}

type LoggerConfig struct {
	Level string `env:"LOGGER_LEVEL" envDefault:"info"`
}

type ServerConfig struct {
	Host            string `env:"SERVER_HOST"             envDefault:"127.0.0.1"`
	APIPort         int    `env:"SERVER_API_PORT"         envDefault:"8000"`
	InternalPort    int    `env:"SERVER_INTERNAL_PORT"    envDefault:"8001"`
	HealthcheckPort int    `env:"SERVER_HEALTHCHECK_PORT" envDefault:"8081"`
}

type AccessConfig struct {
	Sources       []string `env:"IDENTITY_SOURCES"`
	AdminSource   string   `env:"BOOTSTRAP_IDENTITY_SOURCE"`
	AdminSubject  string   `env:"BOOTSTRAP_EXTERNAL_SUBJECT"`
	AllowCreation bool     `env:"ALLOW_ORGANIZATION_CREATION"`
	ResourceTypes []string `env:"RESOURCE_TYPES"`
}

type PostgresConfig struct {
	URL      string `env:"DATABASE_URL"`
	Host     string `env:"POSTGRES_HOST"`
	Port     int    `env:"POSTGRES_PORT"     envDefault:"5432"`
	Database string `env:"POSTGRES_DATABASE"`
	Username string `env:"POSTGRES_USERNAME"`
	Password string `env:"POSTGRES_PASSWORD"`
	SSLMode  string `env:"POSTGRES_SSLMODE"  envDefault:"require"`
}

func (c PostgresConfig) DSN() string {
	if c.URL != "" {
		return c.URL
	}
	u := url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(c.Host, strconv.Itoa(c.Port)),
		Path:     "/" + c.Database,
		User:     url.UserPassword(c.Username, c.Password),
		RawQuery: "sslmode=" + url.QueryEscape(c.SSLMode),
	}
	return u.String()
}

func NewConfig() (Config, error) {
	var c Config
	for _, group := range []any{&c.Database, &c.Logger, &c.Server, &c.Access} {
		if err := env.Parse(group); err != nil {
			return Config{}, err
		}
	}
	if c.Database.URL == "" &&
		(c.Database.Host == "" || c.Database.Database == "" || c.Database.Username == "") {
		return Config{}, fmt.Errorf("PostgreSQL settings required")
	}
	return c, nil
}
