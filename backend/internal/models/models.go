package models

import "time"

// User represents a platform user
type User struct {
	ID        string    `json:"id" bson:"_id,omitempty"`
	Phone     string    `json:"phone" bson:"phone"`
	Credits   int       `json:"credits" bson:"credits"`
	IsAdmin   bool      `json:"is_admin" bson:"is_admin"`
	CreatedAt time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt time.Time `json:"updated_at" bson:"updated_at"`
}

// OTP represents an OTP verification record
type OTP struct {
	ID        string    `json:"id" bson:"_id,omitempty"`
	Phone     string    `json:"phone" bson:"phone"`
	Code      string    `json:"code" bson:"code"`
	ExpiresAt time.Time `json:"expires_at" bson:"expires_at"`
	Verified  bool      `json:"verified" bson:"verified"`
	CreatedAt time.Time `json:"created_at" bson:"created_at"`
}

// Job represents an AI generation job
type Job struct {
	ID             string    `json:"id" bson:"_id,omitempty"`
	UserID         string    `json:"user_id" bson:"user_id"`
	Status         string    `json:"status" bson:"status"`
	TshirtColor    string    `json:"tshirt_color" bson:"tshirt_color"`
	TshirtType     string    `json:"tshirt_type" bson:"tshirt_type"`
	DesignImageURL string    `json:"design_image_url" bson:"design_image_url"`
	ResultImageURL string    `json:"result_image_url,omitempty" bson:"result_image_url,omitempty"`
	ErrorMessage   string    `json:"error_message,omitempty" bson:"error_message,omitempty"`
	CreatedAt      time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt      time.Time `json:"updated_at" bson:"updated_at"`
}

// Order represents a T-shirt order
type Order struct {
	ID              string    `json:"id" bson:"_id,omitempty"`
	UserID          string    `json:"user_id" bson:"user_id"`
	TshirtColor     string    `json:"tshirt_color" bson:"tshirt_color"`
	TshirtType      string    `json:"tshirt_type" bson:"tshirt_type"`
	Size            string    `json:"size" bson:"size"`
	DesignImageURL  string    `json:"design_image_url" bson:"design_image_url"`
	PreviewImageURL string    `json:"preview_image_url" bson:"preview_image_url"`
	Price           int       `json:"price" bson:"price"`
	Status          string    `json:"status" bson:"status"`
	PaymentID       string    `json:"payment_id,omitempty" bson:"payment_id,omitempty"`
	PaymentStatus   string    `json:"payment_status" bson:"payment_status"`
	ShippingAddress Address   `json:"shipping_address" bson:"shipping_address"`
	TrackingID      string    `json:"tracking_id,omitempty" bson:"tracking_id,omitempty"`
	CreatedAt       time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt       time.Time `json:"updated_at" bson:"updated_at"`
}

// Address represents a shipping address
type Address struct {
	Name    string `json:"name" bson:"name"`
	Line1   string `json:"line1" bson:"line1"`
	Line2   string `json:"line2,omitempty" bson:"line2,omitempty"`
	City    string `json:"city" bson:"city"`
	State   string `json:"state" bson:"state"`
	Pincode string `json:"pincode" bson:"pincode"`
	Phone   string `json:"phone" bson:"phone"`
}

// Payment represents a payment record
type Payment struct {
	ID                string    `json:"id" bson:"_id,omitempty"`
	OrderID           string    `json:"order_id" bson:"order_id"`
	UserID            string    `json:"user_id" bson:"user_id"`
	RazorpayOrderID   string    `json:"razorpay_order_id" bson:"razorpay_order_id"`
	RazorpayPaymentID string    `json:"razorpay_payment_id,omitempty" bson:"razorpay_payment_id,omitempty"`
	RazorpaySignature string    `json:"razorpay_signature,omitempty" bson:"razorpay_signature,omitempty"`
	Amount            int       `json:"amount" bson:"amount"`
	Currency          string    `json:"currency" bson:"currency"`
	Status            string    `json:"status" bson:"status"`
	CreatedAt         time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt         time.Time `json:"updated_at" bson:"updated_at"`
}

// TshirtConfig for inventory
type TshirtConfig struct {
	Colors      []ColorOption `json:"colors"`
	Types       []TypeOption  `json:"types"`
	Sizes       []string      `json:"sizes"`
	Price       int           `json:"price"`
	IsAvailable bool          `json:"is_available"`
}

type ColorOption struct {
	Name    string `json:"name"`
	Hex     string `json:"hex"`
	Enabled bool   `json:"enabled"`
}

type TypeOption struct {
	Name    string `json:"name"`
	Slug    string `json:"slug"`
	Enabled bool   `json:"enabled"`
}

func GetTshirtConfig() TshirtConfig {
	return TshirtConfig{
		Colors: []ColorOption{
			{Name: "Black", Hex: "#000000", Enabled: true},
			{Name: "White", Hex: "#FFFFFF", Enabled: true},
			{Name: "Navy", Hex: "#1B2A4A", Enabled: true},
		},
		Types: []TypeOption{
			{Name: "Round Neck", Slug: "round-neck", Enabled: true},
			{Name: "Oversized", Slug: "oversized", Enabled: true},
		},
		Sizes:       []string{"S", "M", "L", "XL", "XXL"},
		Price:       49900,
		IsAvailable: true,
	}
}
