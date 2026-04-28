package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"time"

	"tshirt-platform/internal/config"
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

type CreatePaymentRequest struct {
	OrderID string `json:"order_id" binding:"required"`
}

type VerifyPaymentRequest struct {
	RazorpayOrderID   string `json:"razorpay_order_id" binding:"required"`
	RazorpayPaymentID string `json:"razorpay_payment_id" binding:"required"`
	RazorpaySignature string `json:"razorpay_signature" binding:"required"`
}

type WebhookPayload struct {
	Event   string                 `json:"event"`
	Payload map[string]interface{} `json:"payload"`
}

// CreatePayment initiates a payment for an order
func (h *Handler) CreatePayment(c *gin.Context) {
	userID := c.GetString("user_id")

	var req CreatePaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "order_id is required"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Find the order
	var order models.Order
	err := h.db.Collection("orders").FindOne(ctx, bson.M{
		"_id":     req.OrderID,
		"user_id": userID,
	}).Decode(&order)

	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Order not found"})
		return
	}

	if order.PaymentStatus == "paid" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Order already paid"})
		return
	}

	// In production, create Razorpay order via API
	// For MVP, we simulate the order creation
	razorpayOrderID := "order_" + uuid.New().String()[:20]

	if h.cfg.RazorpayKeyID != "" {
		// TODO: Integrate actual Razorpay API
		// razorpayOrderID = createRazorpayOrder(order.Price, "INR")
	}

	payment := models.Payment{
		ID:              uuid.New().String(),
		OrderID:         order.ID,
		UserID:          userID,
		RazorpayOrderID: razorpayOrderID,
		Amount:          order.Price,
		Currency:        "INR",
		Status:          "created",
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}

	_, err = h.db.Collection("payments").InsertOne(ctx, payment)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create payment"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"payment_id":       payment.ID,
		"razorpay_order_id": razorpayOrderID,
		"razorpay_key_id":  h.cfg.RazorpayKeyID,
		"amount":           order.Price,
		"currency":         "INR",
		"order_id":         order.ID,
	})
}

// VerifyPayment verifies the Razorpay payment signature
func (h *Handler) VerifyPayment(c *gin.Context) {
	userID := c.GetString("user_id")

	var req VerifyPaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "All payment fields are required"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Find payment by razorpay order ID
	var payment models.Payment
	err := h.db.Collection("payments").FindOne(ctx, bson.M{
		"razorpay_order_id": req.RazorpayOrderID,
		"user_id":           userID,
	}).Decode(&payment)

	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Payment not found"})
		return
	}

	// Verify signature
	if h.cfg.RazorpaySecret != "" {
		expectedSig := generateSignature(req.RazorpayOrderID+"|"+req.RazorpayPaymentID, h.cfg.RazorpaySecret)
		if expectedSig != req.RazorpaySignature {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payment signature"})
			return
		}
	}

	// Update payment
	_, err = h.db.Collection("payments").UpdateOne(ctx,
		bson.M{"_id": payment.ID},
		bson.M{"$set": bson.M{
			"razorpay_payment_id": req.RazorpayPaymentID,
			"razorpay_signature":  req.RazorpaySignature,
			"status":              "paid",
			"updated_at":          time.Now(),
		}},
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update payment"})
		return
	}

	// Update order status
	_, err = h.db.Collection("orders").UpdateOne(ctx,
		bson.M{"_id": payment.OrderID},
		bson.M{"$set": bson.M{
			"payment_id":     req.RazorpayPaymentID,
			"payment_status": "paid",
			"status":         "confirmed",
			"updated_at":     time.Now(),
		}},
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update order"})
		return
	}

	// Send payment confirmation notification
	var order models.Order
	h.db.Collection("orders").FindOne(ctx, bson.M{"_id": payment.OrderID}).Decode(&order)
	if order.ShippingAddress.Phone != "" {
		utils.SendSMS(order.ShippingAddress.Phone,
			"Payment confirmed for your PrintMyTee order #"+payment.OrderID[:8]+"! ₹499 received. Your T-shirt is being prepared.",
			"HIGH")
	}

	c.JSON(http.StatusOK, gin.H{
		"message":  "Payment verified successfully",
		"order_id": payment.OrderID,
		"status":   "paid",
	})
}

// Webhook handles Razorpay webhook callbacks
func (h *Handler) Webhook(c *gin.Context) {
	var payload WebhookPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload"})
		return
	}

	// In production, verify webhook signature from header
	// sig := c.GetHeader("X-Razorpay-Signature")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	switch payload.Event {
	case "payment.captured":
		// Extract payment details from payload
		if paymentEntity, ok := payload.Payload["payment"].(map[string]interface{}); ok {
			if entity, ok := paymentEntity["entity"].(map[string]interface{}); ok {
				razorpayOrderID, _ := entity["order_id"].(string)

				// Update payment and order
				h.db.Collection("payments").UpdateOne(ctx,
					bson.M{"razorpay_order_id": razorpayOrderID},
					bson.M{"$set": bson.M{"status": "paid", "updated_at": time.Now()}},
				)

				var payment models.Payment
				h.db.Collection("payments").FindOne(ctx, bson.M{"razorpay_order_id": razorpayOrderID}).Decode(&payment)

				if payment.OrderID != "" {
					h.db.Collection("orders").UpdateOne(ctx,
						bson.M{"_id": payment.OrderID},
						bson.M{"$set": bson.M{
							"payment_status": "paid",
							"status":         "confirmed",
							"updated_at":     time.Now(),
						}},
					)
				}
			}
		}
	case "payment.failed":
		// Handle failed payment
		if paymentEntity, ok := payload.Payload["payment"].(map[string]interface{}); ok {
			if entity, ok := paymentEntity["entity"].(map[string]interface{}); ok {
				razorpayOrderID, _ := entity["order_id"].(string)
				h.db.Collection("payments").UpdateOne(ctx,
					bson.M{"razorpay_order_id": razorpayOrderID},
					bson.M{"$set": bson.M{"status": "failed", "updated_at": time.Now()}},
				)
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func generateSignature(data, secret string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}
