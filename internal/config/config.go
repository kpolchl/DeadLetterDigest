package config

import (
	"os"
	"time"
	_ "time/tzdata"
)

type Config struct {
	Addr        string
	DBPath      string
	Location    *time.Location
	HTTPTimeout time.Duration
}

func Load() Config {
	addr := getEnv("ADDR", ":8080")
	dbPath := getEnv("DB_PATH", "daily.db")
	tzName := getEnv("TZ", "Europe/Warsaw")

	loc, err := time.LoadLocation(tzName)
	if err != nil {
		loc = time.Local
	}

	return Config{
		Addr:        addr,
		DBPath:      dbPath,
		Location:    loc,
		HTTPTimeout: 5 * time.Second,
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
