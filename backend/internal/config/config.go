package config

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port               string
	GinMode            string
	Timezone           string
	AppBaseURL         string
	DatabaseURL        string
	DBHost             string
	DBPort             string
	DBUser             string
	DBPassword         string
	DBName             string
	DBSSLMode          string
	JWTSecret          string
	EncryptionKey      string
	AdminEmail         string
	AdminPassword      string
	AdminName          string
	GeminiAPIKey            string
	GeminiMealModel         string
	GeminiProgressModel     string
	GeminiCoachModel        string
	CloudflareAccountID     string
	CloudflareAIAPIToken    string
	CloudflareMealModel     string
	CloudflareProgressModel string
	CloudflareCoachModel    string
	USDAAPIKey              string
	USDAAPIBaseURL          string
	GarminWorkerURL         string
	GarminWorkerSecret string
	R2AccessKeyID      string
	R2SecretAccessKey  string
	R2AccountID        string
	R2BucketName       string
	VAPIDPublicKey     string
	VAPIDPrivateKey    string
	VAPIDSubject       string
	AssetsDir          string
	UploadDir          string
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func resolveAssetsDir() string {
	if v := strings.TrimSpace(os.Getenv("ASSETS_DIR")); v != "" {
		return v
	}
	candidates := []string{".", ".."}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "db", "001_init.sql")); err == nil {
			return c
		}
	}
	return "."
}

// Load reads environment variables and returns a validated Config.
func Load() *Config {
	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if jwtSecret == "" {
		jwtSecret = "recomp-dev-jwt-secret-change-in-production"
		log.Println("Avís: JWT_SECRET no definit; s'usa clau temporal de desenvolupament.")
	}

	encKey := strings.TrimSpace(os.Getenv("APP_ENCRYPTION_KEY"))
	if encKey == "" {
		encKey = jwtSecret
		log.Println("Avís: APP_ENCRYPTION_KEY no definit; derivant clau de xifrat de JWT_SECRET.")
	}

	if strings.TrimSpace(os.Getenv("USDA_API_KEY")) == "" {
		log.Println("Avís: USDA_API_KEY no definit; s'usarà DEMO_KEY per a FoodData Central (límit estricte de peticions).")
	}

	return &Config{
		Port:                envOr("PORT", "8080"),
		GinMode:             envOr("GIN_MODE", "debug"),
		Timezone:            envOr("TZ", "Europe/Madrid"),
		AppBaseURL:          envOr("APP_BASE_URL", "http://localhost:3000"),
		DatabaseURL:         strings.TrimSpace(os.Getenv("DATABASE_URL")),
		DBHost:              envOr("DB_HOST", "localhost"),
		DBPort:              envOr("DB_PORT", "5432"),
		DBUser:              envOr("DB_USER", "recomp"),
		DBPassword:          envOr("DB_PASSWORD", "recomp"),
		DBName:              envOr("DB_NAME", "recomp"),
		DBSSLMode:           envOr("DB_SSLMODE", "disable"),
		JWTSecret:           jwtSecret,
		EncryptionKey:       encKey,
		AdminEmail:          strings.TrimSpace(os.Getenv("ADMIN_EMAIL")),
		AdminPassword:       strings.TrimSpace(os.Getenv("ADMIN_PASSWORD")),
		AdminName:           envOr("ADMIN_NAME", "Master"),
		GeminiAPIKey:            strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		GeminiMealModel:         envOr("GEMINI_MEAL_MODEL", "gemini-3.5-flash-lite"),
		GeminiProgressModel:     envOr("GEMINI_PROGRESS_MODEL", "gemini-3.5-flash-lite"),
		GeminiCoachModel:        envOr("GEMINI_COACH_MODEL", "gemini-3.5-flash-lite"),
		CloudflareAccountID:     envOr("CLOUDFLARE_ACCOUNT_ID", strings.TrimSpace(os.Getenv("R2_ACCOUNT_ID"))),
		CloudflareAIAPIToken:    strings.TrimSpace(os.Getenv("CLOUDFLARE_AI_API_TOKEN")),
		CloudflareMealModel:     envOr("CLOUDFLARE_MEAL_MODEL", "@cf/meta/llama-4-scout-17b-16e-instruct"),
		CloudflareProgressModel: envOr("CLOUDFLARE_PROGRESS_MODEL", "@cf/meta/llama-4-scout-17b-16e-instruct"),
		CloudflareCoachModel:    envOr("CLOUDFLARE_COACH_MODEL", "@cf/meta/llama-4-scout-17b-16e-instruct"),
		USDAAPIKey:              envOr("USDA_API_KEY", "DEMO_KEY"),
		USDAAPIBaseURL:          envOr("USDA_API_BASE_URL", "https://api.nal.usda.gov/fdc/v1"),
		GarminWorkerURL:         envOr("GARMIN_WORKER_URL", "http://recomp-garmin-worker:8001"),
		GarminWorkerSecret:  strings.TrimSpace(os.Getenv("GARMIN_WORKER_SECRET")),
		R2AccessKeyID:       strings.TrimSpace(os.Getenv("R2_ACCESS_KEY_ID")),
		R2SecretAccessKey:   strings.TrimSpace(os.Getenv("R2_SECRET_ACCESS_KEY")),
		R2AccountID:         strings.TrimSpace(os.Getenv("R2_ACCOUNT_ID")),
		R2BucketName:        strings.TrimSpace(os.Getenv("R2_BUCKET_NAME")),
		VAPIDPublicKey:      strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey:     strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY")),
		VAPIDSubject:        envOr("VAPID_SUBJECT", "mailto:admin@recomp.cat"),
		AssetsDir:           resolveAssetsDir(),
		UploadDir:           envOr("UPLOAD_DIR", filepath.Join(".", "uploads")),
	}
}
