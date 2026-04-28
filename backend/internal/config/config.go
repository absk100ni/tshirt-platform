package config

import "os"

type Config struct {
	Port           string
	MongoURI       string
	MongoDB        string
	RedisAddr      string
	JWTSecret      string
	AIServiceURL   string
	S3Bucket       string
	S3Region       string
	RazorpayKeyID  string
	RazorpaySecret string
	OTPService      string
	Environment     string
	OpenAIKey       string
	MSG91AuthKey    string
	MSG91TemplateID string
}

func Load() *Config {
	return &Config{
		Port:           getEnv("PORT", "8080"),
		MongoURI:       getEnv("MONGO_URI", "mongodb://localhost:27017/tshirt_platform"),
		MongoDB:        getEnv("MONGO_DB", "tshirt_platform"),
		RedisAddr:      getEnv("REDIS_ADDR", "localhost:6379"),
		JWTSecret:      getEnv("JWT_SECRET", "dev-secret-key"),
		AIServiceURL:   getEnv("AI_SERVICE_URL", "http://localhost:8000"),
		S3Bucket:       getEnv("S3_BUCKET", "tshirt-designs"),
		S3Region:       getEnv("S3_REGION", "ap-south-1"),
		RazorpayKeyID:  getEnv("RAZORPAY_KEY_ID", ""),
		RazorpaySecret: getEnv("RAZORPAY_KEY_SECRET", ""),
		OTPService:     getEnv("OTP_SERVICE", "mock"),
		Environment:    getEnv("ENVIRONMENT", "development"),
		OpenAIKey:       getEnv("OPENAI_API_KEY", ""),
		MSG91AuthKey:    getEnv("MSG91_AUTH_KEY", ""),
		MSG91TemplateID: getEnv("MSG91_TEMPLATE_ID", ""),
	}
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
