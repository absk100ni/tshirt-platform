package order

import (
	"context"
	"net/http"
	"time"

	"tshirt-platform/internal/models"
	"tshirt-platform/pkg/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Handler struct {
	db *mongo.Database
}

func NewHandler(db *mongo.Database) *Handler {
	return &Handler{db: db}
}

type CreateOrderRequest struct {
	TshirtColor     string         `json:"tshirt_color" binding:"required"`
	TshirtType      string         `json:"tshirt_type" binding:"required"`
	Size            string         `json:"size" binding:"required"`
	DesignImageURL  string         `json:"design_image_url" binding:"required"`
	PreviewImageURL string         `json:"preview_image_url" binding:"required"`
	ShippingAddress models.Address `json:"shipping_address" binding:"required"`
}

type UpdateStatusRequest struct {
	Status     string `json:"status" binding:"required"`
	TrackingID string `json:"tracking_id,omitempty"`
}

// CreateOrder creates a new order
func (h *Handler) CreateOrder(c *gin.Context) {
	userID := c.GetString("user_id")

	var req CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "All fields are required", "details": err.Error()})
		return
	}

	// Validate size
	config := models.GetTshirtConfig()
	validSize := false
	for _, s := range config.Sizes {
		if s == req.Size {
			validSize = true
			break
		}
	}
	if !validSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid size"})
		return
	}

	// Validate address
	if req.ShippingAddress.Name == "" || req.ShippingAddress.Line1 == "" ||
		req.ShippingAddress.City == "" || req.ShippingAddress.State == "" ||
		req.ShippingAddress.Pincode == "" || req.ShippingAddress.Phone == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Complete shipping address is required"})
		return
	}

	order := models.Order{
		ID:              uuid.New().String(),
		UserID:          userID,
		TshirtColor:     req.TshirtColor,
		TshirtType:      req.TshirtType,
		Size:            req.Size,
		DesignImageURL:  req.DesignImageURL,
		PreviewImageURL: req.PreviewImageURL,
		Price:           config.Price,
		Status:          "placed",
		PaymentStatus:   "pending",
		ShippingAddress: req.ShippingAddress,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := h.db.Collection("orders").InsertOne(ctx, order)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create order"})
		return
	}

	// Send order confirmation SMS
	utils.SendSMS(req.ShippingAddress.Phone,
		"Your PrintMyTee order has been placed! Order ID: "+order.ID[:8]+". Amount: ₹499. We'll update you on shipping.",
		"HIGH")

	c.JSON(http.StatusCreated, order)
}

// GetOrder returns a specific order
func (h *Handler) GetOrder(c *gin.Context) {
	orderID := c.Param("id")
	userID := c.GetString("user_id")
	isAdmin, _ := c.Get("is_admin")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	filter := bson.M{"_id": orderID}
	if isAdmin == nil || !isAdmin.(bool) {
		filter["user_id"] = userID
	}

	var order models.Order
	err := h.db.Collection("orders").FindOne(ctx, filter).Decode(&order)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Order not found"})
		return
	}

	c.JSON(http.StatusOK, order)
}

// ListOrders returns user's orders
func (h *Handler) ListOrders(c *gin.Context) {
	userID := c.GetString("user_id")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	opts := options.Find().SetSort(bson.M{"created_at": -1})
	cursor, err := h.db.Collection("orders").Find(ctx, bson.M{"user_id": userID}, opts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch orders"})
		return
	}
	defer cursor.Close(ctx)

	var orders []models.Order
	if err := cursor.All(ctx, &orders); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode orders"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"orders": orders})
}

// ListAllOrders returns all orders (admin only)
func (h *Handler) ListAllOrders(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	status := c.Query("status")
	filter := bson.M{}
	if status != "" {
		filter["status"] = status
	}

	opts := options.Find().SetSort(bson.M{"created_at": -1})
	cursor, err := h.db.Collection("orders").Find(ctx, filter, opts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch orders"})
		return
	}
	defer cursor.Close(ctx)

	var orders []models.Order
	if err := cursor.All(ctx, &orders); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode orders"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"orders": orders,
		"total":  len(orders),
	})
}

// UpdateOrderStatus updates order status (admin only)
func (h *Handler) UpdateOrderStatus(c *gin.Context) {
	orderID := c.Param("id")

	var req UpdateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Status is required"})
		return
	}

	validStatuses := map[string]bool{
		"placed": true, "confirmed": true, "processing": true,
		"shipped": true, "delivered": true, "cancelled": true,
	}
	if !validStatuses[req.Status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid status"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	update := bson.M{
		"$set": bson.M{
			"status":     req.Status,
			"updated_at": time.Now(),
		},
	}

	if req.TrackingID != "" {
		update["$set"].(bson.M)["tracking_id"] = req.TrackingID
	}

	result, err := h.db.Collection("orders").UpdateOne(ctx, bson.M{"_id": orderID}, update)
	if err != nil || result.MatchedCount == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Order not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Order status updated"})
}
