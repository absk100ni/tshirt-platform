package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"time"

	"tshirt-platform/internal/config"
	"tshirt-platform/internal/middleware"
	"tshirt-platform/internal/models"
	"tshirt-platform/pkg/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type Handler struct {
	db  *mongo.Database
	cfg *config.Config
}

func NewHandler(db *mongo.Database, cfg *config.Config) *Handler {
	return &Handler{db: db, cfg: cfg}
}

type SendOTPRequest struct {
	Phone string `json:"phone" binding:"required"`
}

type VerifyOTPRequest struct {
	Phone string `json:"phone" binding:"required"`
	Code  string `json:"code" binding:"required"`
}

// sendOTPviaMSG91 sends OTP via MSG91 API
func (h *Handler) sendOTPviaMSG91(phone string) error {
	formattedPhone := phone
	if len(phone) == 10 {
		formattedPhone = "91" + phone
	}

	// Build URL — template_id is optional, MSG91 uses default if not set
	url := "https://control.msg91.com/api/v5/otp?mobile=" + formattedPhone
	if h.cfg.MSG91TemplateID != "" {
		url += "&template_id=" + h.cfg.MSG91TemplateID
	}
	url += "&otp_length=6&otp_expiry=5"

	req, err := http.NewRequest("POST", url, nil)
	if err != nil {
		return fmt.Errorf("MSG91 request creation failed: %w", err)
	}
	req.Header.Set("authkey", h.cfg.MSG91AuthKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("MSG91 API call failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	log.Printf("📱 MSG91 SendOTP [%d]: %s → %s", resp.StatusCode, formattedPhone, string(body))

	if resp.StatusCode != 200 {
		return fmt.Errorf("MSG91 returned %d: %s", resp.StatusCode, string(body))
	}

	return nil
}

// verifyOTPviaMSG91 verifies OTP via MSG91 API
func (h *Handler) verifyOTPviaMSG91(phone, otp string) (bool, error) {
	formattedPhone := phone
	if len(phone) == 10 {
		formattedPhone = "91" + phone
	}

	url := fmt.Sprintf("https://control.msg91.com/api/v5/otp/verify?mobile=%s&otp=%s",
		formattedPhone, otp)

	req, err := http.NewRequest("POST", url, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("authkey", h.cfg.MSG91AuthKey)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	log.Printf("📱 MSG91 VerifyOTP [%d]: %s", resp.StatusCode, string(body))

	var result map[string]interface{}
	json.Unmarshal(body, &result)

	// MSG91 returns {"message":"OTP verified successfully","type":"success"}
	if msgType, ok := result["type"].(string); ok && msgType == "success" {
		return true, nil
	}

	return false, nil
}

// SendOTP generates and sends an OTP to the user's phone
func (h *Handler) SendOTP(c *gin.Context) {
	var req SendOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Phone number is required"})
		return
	}

	if len(req.Phone) < 10 || len(req.Phone) > 13 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid phone number"})
		return
	}

	response := gin.H{
		"message": "OTP sent successfully",
		"phone":   req.Phone,
	}

	// Use MSG91 if configured
	if h.cfg.OTPService == "msg91" && h.cfg.MSG91AuthKey != "" {
		err := h.sendOTPviaMSG91(req.Phone)
		if err != nil {
			log.Printf("❌ MSG91 OTP send failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send OTP"})
			return
		}
		// MSG91 generates and sends its own OTP, we don't store it locally
		c.JSON(http.StatusOK, response)
		return
	}

	// Fallback: Mock OTP mode
	code := fmt.Sprintf("%06d", rand.Intn(1000000))
	if h.cfg.OTPService == "mock" {
		code = "123456"
	}

	otp := models.OTP{
		ID:        uuid.New().String(),
		Phone:     req.Phone,
		Code:      code,
		ExpiresAt: time.Now().Add(5 * time.Minute),
		Verified:  false,
		CreatedAt: time.Now(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, _ = h.db.Collection("otps").DeleteMany(ctx, bson.M{"phone": req.Phone})
	_, err := h.db.Collection("otps").InsertOne(ctx, otp)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate OTP"})
		return
	}

	// Send via notification service (non-blocking)
	utils.SendSMS(req.Phone, fmt.Sprintf("Your PrintMyTee OTP is: %s", code), "HIGH")

	if h.cfg.Environment == "development" {
		response["otp"] = code
	}

	c.JSON(http.StatusOK, response)
}

// VerifyOTP verifies the OTP and returns a JWT token
func (h *Handler) VerifyOTP(c *gin.Context) {
	var req VerifyOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Phone and code are required"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Use MSG91 verification if configured
	if h.cfg.OTPService == "msg91" && h.cfg.MSG91AuthKey != "" {
		verified, err := h.verifyOTPviaMSG91(req.Phone, req.Code)
		if err != nil {
			log.Printf("❌ MSG91 verify error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "OTP verification failed"})
			return
		}
		if !verified {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid OTP"})
			return
		}
		// MSG91 verified → skip local DB check, go straight to user creation
	} else {
		// Local OTP verification
		var otp models.OTP
		err := h.db.Collection("otps").FindOne(ctx, bson.M{
			"phone":    req.Phone,
			"code":     req.Code,
			"verified": false,
		}).Decode(&otp)

		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid OTP"})
			return
		}

		if time.Now().After(otp.ExpiresAt) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "OTP expired"})
			return
		}

		_, _ = h.db.Collection("otps").UpdateOne(ctx,
			bson.M{"_id": otp.ID},
			bson.M{"$set": bson.M{"verified": true}},
		)
	}

	// Find or create user
	var user models.User
	findErr := h.db.Collection("users").FindOne(ctx, bson.M{"phone": req.Phone}).Decode(&user)

	if findErr == mongo.ErrNoDocuments {
		// Create new user with 999 credits for dev (2 in production)
		user = models.User{
			ID:        uuid.New().String(),
			Phone:     req.Phone,
			Credits:   999,
			IsAdmin:   false,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		_, insertErr := h.db.Collection("users").InsertOne(ctx, user)
		if insertErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create user"})
			return
		}
	} else if findErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
		return
	}

	// Generate JWT
	token, err := middleware.GenerateToken(user.ID, user.Phone, h.cfg.JWTSecret, user.IsAdmin)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token": token,
		"user":  user,
	})
}
