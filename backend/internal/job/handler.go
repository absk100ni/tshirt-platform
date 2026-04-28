package job

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"tshirt-platform/internal/config"
	"tshirt-platform/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

const (
	JobQueueKey    = "tshirt:job:queue"
	MaxFileSize    = 5 << 20 // 5MB
	AllowedExts    = ".jpg,.jpeg,.png,.webp"
)

type Handler struct {
	db  *mongo.Database
	rdb *redis.Client
	cfg *config.Config
}

func NewHandler(db *mongo.Database, rdb *redis.Client, cfg *config.Config) *Handler {
	return &Handler{db: db, rdb: rdb, cfg: cfg}
}

type GenerateRequest struct {
	TshirtColor    string `json:"tshirt_color" binding:"required"`
	TshirtType     string `json:"tshirt_type" binding:"required"`
	DesignImageURL string `json:"design_image_url" binding:"required"`
}

// Upload handles design image upload
func (h *Handler) Upload(c *gin.Context) {
	file, header, err := c.Request.FormFile("design")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Design image is required"})
		return
	}
	defer file.Close()

	// Validate file size
	if header.Size > MaxFileSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": "File too large. Max 5MB allowed"})
		return
	}

	// Validate file extension
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !strings.Contains(AllowedExts, ext) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid file type. Allowed: jpg, jpeg, png, webp"})
		return
	}

	// Read file bytes
	fileBytes, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read file"})
		return
	}

	// Generate unique filename
	filename := fmt.Sprintf("designs/%s%s", uuid.New().String(), ext)

	// Upload to AI service's local storage (in production, use S3)
	imageURL, err := h.uploadToAIService(fileBytes, filename, header.Header.Get("Content-Type"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to upload image"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"image_url": imageURL,
		"filename":  filename,
	})
}

func (h *Handler) uploadToAIService(data []byte, filename, contentType string) (string, error) {
	// For MVP, upload to AI service local storage
	url := fmt.Sprintf("%s/upload", h.cfg.AIServiceURL)

	// Create multipart request
	body := &strings.Reader{}
	_ = body // placeholder

	// Simple approach: POST raw bytes with filename header
	req, err := http.NewRequest("POST", url, strings.NewReader(string(data)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-Filename", filename)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}

	return result["image_url"], nil
}

// Generate creates a new AI generation job
func (h *Handler) Generate(c *gin.Context) {
	userID := c.GetString("user_id")

	var req GenerateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "tshirt_color, tshirt_type, and design_image_url are required"})
		return
	}

	designImageURL := req.DesignImageURL

	// Validate color and type
	cfg := models.GetTshirtConfig()
	validColor := false
	for _, color := range cfg.Colors {
		if strings.EqualFold(color.Name, req.TshirtColor) {
			validColor = true
			break
		}
	}
	if !validColor {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid tshirt color"})
		return
	}

	validType := false
	for _, t := range cfg.Types {
		if strings.EqualFold(t.Slug, req.TshirtType) || strings.EqualFold(t.Name, req.TshirtType) {
			validType = true
			break
		}
	}
	if !validType {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid tshirt type"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Check and deduct credits BEFORE processing
	result := h.db.Collection("users").FindOneAndUpdate(ctx,
		bson.M{"_id": userID, "credits": bson.M{"$gt": 0}},
		bson.M{"$inc": bson.M{"credits": -1}, "$set": bson.M{"updated_at": time.Now()}},
	)

	if result.Err() != nil {
		c.JSON(http.StatusPaymentRequired, gin.H{
			"error":   "Insufficient credits",
			"credits": 0,
		})
		return
	}

	// Create job
	job := models.Job{
		ID:             uuid.New().String(),
		UserID:         userID,
		Status:         "pending",
		TshirtColor:    req.TshirtColor,
		TshirtType:     req.TshirtType,
		DesignImageURL: designImageURL,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	_, err := h.db.Collection("jobs").InsertOne(ctx, job)
	if err != nil {
		// Refund credit on failure
		h.db.Collection("users").UpdateOne(ctx,
			bson.M{"_id": userID},
			bson.M{"$inc": bson.M{"credits": 1}},
		)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create job"})
		return
	}

	// Push job to Redis queue
	jobData, _ := json.Marshal(job)
	err = h.rdb.LPush(ctx, JobQueueKey, string(jobData)).Err()
	if err != nil {
		// Update job status to failed
		h.db.Collection("jobs").UpdateOne(ctx,
			bson.M{"_id": job.ID},
			bson.M{"$set": bson.M{"status": "failed", "error_message": "Queue error"}},
		)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to queue job"})
		return
	}

	// Get remaining credits
	var user models.User
	h.db.Collection("users").FindOne(ctx, bson.M{"_id": userID}).Decode(&user)

	c.JSON(http.StatusAccepted, gin.H{
		"job_id":            job.ID,
		"status":            job.Status,
		"remaining_credits": user.Credits,
	})
}

// GetJob returns job status and result
func (h *Handler) GetJob(c *gin.Context) {
	jobID := c.Param("id")
	userID := c.GetString("user_id")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var job models.Job
	err := h.db.Collection("jobs").FindOne(ctx, bson.M{
		"_id":     jobID,
		"user_id": userID,
	}).Decode(&job)

	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job not found"})
		return
	}

	c.JSON(http.StatusOK, job)
}

// ListJobs returns user's jobs
func (h *Handler) ListJobs(c *gin.Context) {
	userID := c.GetString("user_id")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cursor, err := h.db.Collection("jobs").Find(ctx, bson.M{"user_id": userID})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch jobs"})
		return
	}
	defer cursor.Close(ctx)

	var jobs []models.Job
	if err := cursor.All(ctx, &jobs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode jobs"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"jobs": jobs})
}
