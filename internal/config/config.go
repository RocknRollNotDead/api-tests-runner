// Package config provides application configuration loaded from environment variables.
package config

import (
	"os"

	"github.com/zhukovsd/roadmap-projects-api-test-runner/internal/logger"
)

type Config struct {
	RestAPIKey       string
	PostgresUsername string
	PostgresPassword string
	PostgresDB       string
	PostgresHost     string
	PostgresPort     string
	PostgresSchema   string
}

const RESTAPIKey = "REST_API_KEY"

const PostgresUsername = "POSTGRES_USER"
const PostgresPassword = "POSTGRES_PASSWORD"
const PostgresDB = "POSTGRES_DB"
const PostgresHost = "POSTGRES_HOST"
const PostgresPort = "POSTGRES_PORT"
const PostgresSchema = "POSTGRES_SCHEMA"

var cfg Config

func init() {
	logger.Info("Initialising configuration")

	cfg.RestAPIKey = requireEnv(RESTAPIKey)
	cfg.PostgresUsername = requireEnv(PostgresUsername)
	cfg.PostgresPassword = requireEnv(PostgresPassword)
	cfg.PostgresDB = requireEnv(PostgresDB)
	cfg.PostgresHost = requireEnv(PostgresHost)
	cfg.PostgresPort = requireEnv(PostgresPort)
	cfg.PostgresSchema = requireEnv(PostgresSchema)

	logger.Info("Configuration initialised successfully")
}

func requireEnv(key string) string {
	env, found := os.LookupEnv(key)
	if !found {
		panic(logger.Fatal("Environment variable is not set", "variable", key))
	}
	return env
}

func Get() Config {
	return cfg
}
