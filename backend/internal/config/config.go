package config

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Port                   string
	DatabaseURL            string
	MigrationDatabaseURL   string
	DatabaseConnectionMode string

	MigrateTimeout  time.Duration
	MigrationsTable string

	JWTSecret  string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

func Load() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("Файл .env не найден, используются системные переменные")
	}

	connectionMode := getEnv("DB_CONNECTION_MODE", "direct")
	switch connectionMode {
	case "direct", "pooler", "transaction":
	default:
		log.Fatalf("DB_CONNECTION_MODE must be direct, pooler or transaction")
	}
	databaseURL, migrationDatabaseURL := resolveDatabaseURLs(connectionMode)

	cfg := &Config{
		Port:                   getEnv("HTTP_PORT", "8080"),
		DatabaseURL:            databaseURL,
		MigrationDatabaseURL:   migrationDatabaseURL,
		DatabaseConnectionMode: connectionMode,

		MigrateTimeout:  getDuration("MIGRATE_TIMEOUT", 30*time.Second),
		MigrationsTable: getEnv("MIGRATIONS_TABLE", "schema_migrations"),

		JWTSecret:  getEnv("JWT_SECRET", ""),
		AccessTTL:  getDuration("ACCESS_TTL", 15*time.Minute),
		RefreshTTL: getDuration("REFRESH_TTL", 30*24*time.Hour),
	}

	if len(cfg.JWTSecret) < 32 {
		log.Fatal("JWT_SECRET is required (min 32 bytes)")
	}

	return cfg
}

func resolveDatabaseURLs(mode string) (string, string) {
	directURL := getEnv("DIRECT_DATABASE_URL", getEnv("DATABASE_URL", ""))
	poolerURL := getEnv("POOL_DATABASE_URL", "")
	transactionURL := getEnv("TRANSACTION_DATABASE_URL", "")
	migrationURL := getEnv("MIGRATION_DATABASE_URL", "")

	var databaseURL string
	switch mode {
	case "pooler":
		databaseURL = poolerURL
		if !isUsableDatabaseURL(databaseURL) {
			databaseURL = directURL
		}
	case "transaction":
		databaseURL = transactionURL
		if !isUsableDatabaseURL(databaseURL) {
			if isUsableDatabaseURL(directURL) {
				databaseURL = directURL
			} else {
				databaseURL = poolerURL
			}
		}
	default:
		databaseURL = directURL
	}

	if !isUsableDatabaseURL(migrationURL) {
		if mode == "pooler" && isUsableDatabaseURL(poolerURL) {
			migrationURL = poolerURL
		} else if mode == "transaction" && isUsableDatabaseURL(directURL) {
			migrationURL = directURL
		} else if isUsableDatabaseURL(directURL) {
			migrationURL = directURL
		} else {
			migrationURL = databaseURL
		}
	}
	return databaseURL, migrationURL
}

func isUsableDatabaseURL(dsn string) bool {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return false
	}
	return !strings.Contains(dsn, "[HOST]") &&
		!strings.Contains(dsn, "[PASSWORD]") &&
		!strings.Contains(dsn, "[PROJECT_REF]") &&
		!strings.Contains(dsn, "[REGION]")
}

func getEnv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getDuration(k string, def time.Duration) time.Duration {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}

var _ = strconv.Atoi
