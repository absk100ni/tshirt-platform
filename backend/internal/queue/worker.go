package queue

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"tshirt-platform/internal/config"
	"tshirt-platform/internal/models"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

const JobQueueKey = "tshirt:job:queue"

type Worker struct {
	db  *mongo.Database
	rdb *redis.Client
	cfg *config.Config
}

func NewWorker(db *mongo.Database, rdb *redis.Client, cfg *config.Config) *Worker {
	return &Worker{db: db, rdb: rdb, cfg: cfg}
}

type AIGenerateRequest struct {
	TshirtColor    string `json:"tshirt_color"`
	TshirtType     string `json:"tshirt_type"`
	DesignImageURL string `json:"design_image_url"`
}

type AIGenerateResponse struct {
	ImageURL string `json:"image_url"`
	Error    string `json:"error,omitempty"`
}

// Start begins the worker loop
func (w *Worker) Start(ctx context.Context) {
	log.Println("🔧 Worker started, listening for jobs...")

	for {
		select {
		case <-ctx.Done():
			log.Println("Worker shutting down...")
			return
		default:
			w.processNext(ctx)
		}
	}
}

func (w *Worker) processNext(ctx context.Context) {
	// Block-pop from Redis queue with 5s timeout
	result, err := w.rdb.BRPop(ctx, 5*time.Second, JobQueueKey).Result()
	if err != nil {
		if err == redis.Nil {
			return // No jobs, continue polling
		}
		// Don't log context cancelled errors during shutdown
		if ctx.Err() != nil {
			return
		}
		log.Printf("Error popping from queue: %v", err)
		time.Sleep(time.Second)
		return
	}

	if len(result) < 2 {
		return
	}

	var job models.Job
	if err := json.Unmarshal([]byte(result[1]), &job); err != nil {
		log.Printf("Error unmarshaling job: %v", err)
		return
	}

	log.Printf("📦 Processing job %s for user %s", job.ID, job.UserID)

	// Update job status to processing
	w.updateJobStatus(ctx, job.ID, "processing", "", "")

	// Call AI service
	imageURL, err := w.callAIService(job)
	if err != nil {
		log.Printf("❌ Job %s failed: %v", job.ID, err)
		w.updateJobStatus(ctx, job.ID, "failed", "", err.Error())

		// Refund credit on AI failure
		w.db.Collection("users").UpdateOne(ctx,
			bson.M{"_id": job.UserID},
			bson.M{"$inc": bson.M{"credits": 1}},
		)
		return
	}

	// Update job as completed
	w.updateJobStatus(ctx, job.ID, "completed", imageURL, "")
	log.Printf("✅ Job %s completed: %s", job.ID, imageURL)
}

func (w *Worker) callAIService(job models.Job) (string, error) {
	reqBody := AIGenerateRequest{
		TshirtColor:    job.TshirtColor,
		TshirtType:     job.TshirtType,
		DesignImageURL: job.DesignImageURL,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/generate", w.cfg.AIServiceURL)
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("AI service request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("AI service returned %d: %s", resp.StatusCode, string(body))
	}

	var aiResp AIGenerateResponse
	if err := json.Unmarshal(body, &aiResp); err != nil {
		return "", fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if aiResp.Error != "" {
		return "", fmt.Errorf("AI service error: %s", aiResp.Error)
	}

	return aiResp.ImageURL, nil
}

func (w *Worker) updateJobStatus(ctx context.Context, jobID, status, imageURL, errorMsg string) {
	update := bson.M{
		"status":     status,
		"updated_at": time.Now(),
	}

	if imageURL != "" {
		update["result_image_url"] = imageURL
	}
	if errorMsg != "" {
		update["error_message"] = errorMsg
	}

	_, err := w.db.Collection("jobs").UpdateOne(ctx,
		bson.M{"_id": jobID},
		bson.M{"$set": update},
	)
	if err != nil {
		log.Printf("Failed to update job %s status: %v", jobID, err)
	}
}
