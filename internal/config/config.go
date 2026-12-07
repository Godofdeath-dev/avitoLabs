package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	PositionSubscriberBuffer int
	TripCommandsTopic        string
	TripCommandsDLQTopic     string
	ConsumerGroup            string
	ConsumerWorkers          int
	BrokerBrokers            []string
	BrokerTimeout            time.Duration
	TripEventsTopic          string
	PushTransport            string
	PushGRPCAddr             string
	GRPCAddr                 string
	HTTPAddr                 string
	ServiceName              string
	HTTPReadHeaderTimeout    time.Duration
	HTTPReadTimeout          time.Duration
	HTTPWriteTimeout         time.Duration
	HTTPIdleTimeout          time.Duration
	LogLevel                 string
	ShutdownTimeout          time.Duration

	PositionCheckInterval   time.Duration
	PositionStaleAfter      time.Duration
	PositionWorkers         int
	PositionQueueSize       int
	PushHTTPURL             string
	PushRequestTimeout      time.Duration
	DatabaseURL             string
	DatabaseMaxConns        int32
	DatabaseMinConns        int32
	DatabaseMaxConnLifetime time.Duration
	DatabaseConnectTimeout  time.Duration
	DatabaseQueryTimeout    time.Duration
}

func Load() (*Config, error) {
	cfg := &Config{}
	buffer, err := getInt32OrDefault("POSITION_SUBSCRIBER_BUFFER", 16)
	if err != nil {
		return nil, err
	}
	if buffer < 1 {
		return nil, fmt.Errorf("POSITION_SUBSCRIBER_BUFFER must be positive")
	}
	cfg.PositionSubscriberBuffer = int(buffer)
	cfg.GRPCAddr = getEnvOrDefault("GRPC_ADDR", ":9091")
	cfg.ServiceName = getEnvOrDefault("OTEL_SERVICE_NAME", "trip-service")

	// Обязательные переменные (без них сервис не стартует)

	cfg.HTTPAddr, err = getEnvRequired("HTTP_ADDR")
	if err != nil {
		return nil, err
	}

	cfg.DatabaseURL, err = getEnvRequired("DATABASE_URL")
	if err != nil {
		return nil, err
	}

	// Переменные с безопасными дефолтами
	cfg.LogLevel = getEnvOrDefault("LOG_LEVEL", "info")

	shutdownTimeout, err := getDurationOrDefault("SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}
	cfg.ShutdownTimeout = shutdownTimeout

	// Параметры пула БД
	maxConns, err := getInt32OrDefault("DATABASE_MAX_CONNS", 10)
	if err != nil {
		return nil, err
	}
	cfg.DatabaseMaxConns = maxConns

	minConns, err := getInt32OrDefault("DATABASE_MIN_CONNS", 2)
	if err != nil {
		return nil, err
	}
	cfg.DatabaseMinConns = minConns

	lifetime, err := getDurationOrDefault("DATABASE_MAX_CONN_LIFETIME", 30*time.Minute)
	if err != nil {
		return nil, err
	}
	cfg.DatabaseMaxConnLifetime = lifetime

	connTimeout, err := getDurationOrDefault("DATABASE_CONNECT_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}
	cfg.DatabaseConnectTimeout = connTimeout

	queryTimeout, err := getDurationOrDefault("DATABASE_QUERY_TIMEOUT", 3*time.Second)
	if err != nil {
		return nil, err
	}
	cfg.DatabaseQueryTimeout = queryTimeout
	for _, setting := range []struct {
		name     string
		fallback time.Duration
		target   *time.Duration
	}{
		{"HTTP_READ_HEADER_TIMEOUT", 2 * time.Second, &cfg.HTTPReadHeaderTimeout},
		{"HTTP_READ_TIMEOUT", 5 * time.Second, &cfg.HTTPReadTimeout},
		{"HTTP_WRITE_TIMEOUT", 5 * time.Second, &cfg.HTTPWriteTimeout},
		{"HTTP_IDLE_TIMEOUT", 30 * time.Second, &cfg.HTTPIdleTimeout},
	} {
		value, err := getDurationOrDefault(setting.name, setting.fallback)
		if err != nil {
			return nil, err
		}
		*setting.target = value
	}

	if cfg.DatabaseMaxConns <= 0 || cfg.DatabaseMinConns < 0 || cfg.DatabaseMinConns > cfg.DatabaseMaxConns {
		return nil, fmt.Errorf("invalid DATABASE_MIN_CONNS / DATABASE_MAX_CONNS")
	}
	if err := cfg.loadPositions(); err != nil {
		return nil, err
	}
	cfg.BrokerBrokers = strings.Split(getEnvOrDefault("BROKER_BROKERS", "localhost:9092"), ",")
	cfg.TripCommandsTopic = getEnvOrDefault("TRIP_COMMANDS_TOPIC", "trip.commands.v1")
	cfg.TripCommandsDLQTopic = getEnvOrDefault("TRIP_COMMANDS_DLQ_TOPIC", "trip.commands.v1.dlq")
	cfg.ConsumerGroup = getEnvOrDefault("CONSUMER_GROUP", "trip-service")
	workers, err := getInt32OrDefault("CONSUMER_WORKERS", 4)
	if err != nil {
		return nil, err
	}
	if workers < 1 {
		return nil, fmt.Errorf("CONSUMER_WORKERS must be positive")
	}
	cfg.ConsumerWorkers = int(workers)
	cfg.TripEventsTopic = getEnvOrDefault("TRIP_EVENTS_TOPIC", "trip.events.v1")
	cfg.BrokerTimeout, err = getDurationOrDefault("BROKER_TIMEOUT", time.Second*3)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

func getEnvRequired(key string) (string, error) {
	val := os.Getenv(key)
	if val == "" {
		return "", fmt.Errorf("required environment variable %q is not set", key)
	}
	return val, nil
}

func getEnvOrDefault(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func getDurationOrDefault(key string, fallback time.Duration) (time.Duration, error) {
	val := os.Getenv(key)
	if val == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(val)
	if err != nil {
		return 0, fmt.Errorf("invalid duration for %q: %w", key, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be positive", key)
	}
	return d, nil
}

func getInt32OrDefault(key string, fallback int32) (int32, error) {
	val := os.Getenv(key)
	if val == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(val, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid integer for %q: %w", key, err)
	}
	return int32(n), nil
}
