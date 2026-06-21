package config

import (
    "os"
    "strconv"
    "time"
)

// Config holds the runtime configuration for the backend.
type Config struct {
    Port             string
    PrimaryAPIURL    string
    SecondaryAPIURL  string
    FailureThreshold int
    RecoveryTimeout  time.Duration
    RequestTimeout   time.Duration
}

func Load() Config {
    return Config{
        Port:             getEnv("PORT", "8080"),
        PrimaryAPIURL:    getEnv("PRIMARY_API_URL", "http://localhost:8081"),
        SecondaryAPIURL:  getEnv("SECONDARY_API_URL", "http://localhost:8082"),
        FailureThreshold: getIntEnv("FAILURE_THRESHOLD", 5),
        RecoveryTimeout:  getDurationEnv("RECOVERY_TIMEOUT", 10*time.Second),
        RequestTimeout:   getDurationEnv("REQUEST_TIMEOUT", 200*time.Millisecond),
    }
}

func getEnv(key, fallback string) string {
    if value := os.Getenv(key); value != "" {
        return value
    }
    return fallback
}

func getIntEnv(key string, fallback int) int {
    if value := os.Getenv(key); value != "" {
        if parsed, err := strconv.Atoi(value); err == nil {
            return parsed
        }
    }
    return fallback
}

func getDurationEnv(key string, fallback time.Duration) time.Duration {
    if value := os.Getenv(key); value != "" {
        if parsed, err := time.ParseDuration(value); err == nil {
            return parsed
        }
    }
    return fallback
}
