package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"tshirt-platform/internal/config"
	"tshirt-platform/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	SystemPrompt = `You are an AI assistant for PrintMyTee, a custom T-shirt store.
You ONLY help users design and order T-shirts.
You must guide users step-by-step:

1. First, greet them and ask what color T-shirt they'd like (available: Black, White, Navy)
2. Ask for the style/type (Round Neck or Oversized)
3. Ask them to upload their design image
4. Once they upload, help them generate a preview (costs 1 credit)
5. After preview is generated, ask if they want to order
6. If yes, ask for size (S, M, L, XL, XXL) and shipping address

IMPORTANT RULES:
- Do NOT answer questions unrelated to T-shirt design and ordering
- Do NOT make up prices or products. Price is always ₹499
- Do NOT hallucinate features that don't exist
- Keep responses short and friendly (2-3 sentences max)
- Use emojis sparingly to be friendly
- When you need to perform an action, use the available tools
- If user hasn't uploaded a design yet, remind them to use the upload button
- Always confirm before deducting credits or placing orders`

	MaxConversationMessages = 20
)

type Handler struct {
	db  *mongo.Database
	rdb *redis.Client
	cfg *config.Config
}

func NewHandler(db *mongo.Database, rdb *redis.Client, cfg *config.Config) *Handler {
	return &Handler{db: db, rdb: rdb, cfg: cfg}
}

// Request/Response types
type ChatRequest struct {
	Message        string `json:"message" binding:"required"`
	DesignImageURL string `json:"design_image_url,omitempty"`
}

type ChatResponse struct {
	Response   string          `json:"response"`
	ToolResult *ToolCallResult `json:"tool_result,omitempty"`
	State      string          `json:"state"`
}

type ToolCallResult struct {
	Tool   string      `json:"tool"`
	Result interface{} `json:"result"`
}

// Conversation state stored in MongoDB
type Conversation struct {
	ID             string            `json:"id" bson:"_id"`
	UserID         string            `json:"user_id" bson:"user_id"`
	State          string            `json:"state" bson:"state"`
	Messages       []ConversationMsg `json:"messages" bson:"messages"`
	Selections     Selections        `json:"selections" bson:"selections"`
	LastActivityAt time.Time         `json:"last_activity_at" bson:"last_activity_at"`
	CreatedAt      time.Time         `json:"created_at" bson:"created_at"`
}

type ConversationMsg struct {
	Role    string `json:"role" bson:"role"`
	Content string `json:"content" bson:"content"`
}

type Selections struct {
	Color          string `json:"color,omitempty" bson:"color,omitempty"`
	Type           string `json:"type,omitempty" bson:"type,omitempty"`
	Size           string `json:"size,omitempty" bson:"size,omitempty"`
	DesignImageURL string `json:"design_image_url,omitempty" bson:"design_image_url,omitempty"`
	PreviewURL     string `json:"preview_url,omitempty" bson:"preview_url,omitempty"`
	JobID          string `json:"job_id,omitempty" bson:"job_id,omitempty"`
}

// OpenAI compatible types
type LLMRequest struct {
	Model    string       `json:"model"`
	Messages []LLMMessage `json:"messages"`
	Tools    []LLMTool    `json:"tools,omitempty"`
}

type LLMMessage struct {
	Role       string          `json:"role"`
	Content    string          `json:"content"`
	ToolCalls  []LLMToolCall   `json:"tool_calls,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
}

type LLMTool struct {
	Type     string      `json:"type"`
	Function LLMFunction `json:"function"`
}

type LLMFunction struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Parameters  interface{} `json:"parameters"`
}

type LLMToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type LLMResponse struct {
	Choices []struct {
		Message struct {
			Role      string        `json:"role"`
			Content   string        `json:"content"`
			ToolCalls []LLMToolCall `json:"tool_calls,omitempty"`
		} `json:"message"`
	} `json:"choices"`
}

// Chat handles incoming chat messages
func (h *Handler) Chat(c *gin.Context) {
	userID := c.GetString("user_id")

	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Message is required"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Get or create conversation
	conv := h.getOrCreateConversation(ctx, userID)

	// Update design URL if provided
	if req.DesignImageURL != "" {
		conv.Selections.DesignImageURL = req.DesignImageURL
	}

	// Add user message
	conv.Messages = append(conv.Messages, ConversationMsg{
		Role: "user", Content: req.Message,
	})

	// Trim to keep conversation manageable
	if len(conv.Messages) > MaxConversationMessages {
		conv.Messages = conv.Messages[len(conv.Messages)-MaxConversationMessages:]
	}

	// Process with LLM or local logic
	response, toolResult := h.processMessage(ctx, userID, conv, req)

	// Add assistant response
	conv.Messages = append(conv.Messages, ConversationMsg{
		Role: "assistant", Content: response,
	})

	// Save conversation
	conv.LastActivityAt = time.Now()
	h.saveConversation(ctx, conv)

	c.JSON(http.StatusOK, ChatResponse{
		Response:   response,
		ToolResult: toolResult,
		State:      conv.State,
	})
}

// GetConversation returns the current conversation history
func (h *Handler) GetConversation(c *gin.Context) {
	userID := c.GetString("user_id")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conv := h.getOrCreateConversation(ctx, userID)

	c.JSON(http.StatusOK, gin.H{
		"conversation": conv,
	})
}

// ResetConversation clears the conversation
func (h *Handler) ResetConversation(c *gin.Context) {
	userID := c.GetString("user_id")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	h.db.Collection("conversations").DeleteMany(ctx, bson.M{"user_id": userID})

	c.JSON(http.StatusOK, gin.H{"message": "Conversation reset"})
}

func (h *Handler) processMessage(ctx context.Context, userID string, conv *Conversation, req ChatRequest) (string, *ToolCallResult) {
	msg := strings.ToLower(strings.TrimSpace(req.Message))

	// Try LLM first if API key is configured
	if h.cfg.OpenAIKey != "" {
		return h.processWithLLM(ctx, userID, conv, req)
	}

	// Fallback: local state machine logic
	return h.processLocal(ctx, userID, conv, msg, req)
}

// processLocal handles chat with a state machine (no LLM needed)
func (h *Handler) processLocal(ctx context.Context, userID string, conv *Conversation, msg string, req ChatRequest) (string, *ToolCallResult) {

	switch conv.State {
	case "START":
		conv.State = "SELECT_COLOR"
		return "Welcome to PrintMyTee! 🎨 Let's design your custom T-shirt.\n\nFirst, what color would you like?\n• ⚫ Black\n• ⚪ White\n• 🔵 Navy", nil

	case "SELECT_COLOR":
		color := extractColor(msg)
		if color == "" {
			return "I didn't catch that. Please choose a color:\n• ⚫ Black\n• ⚪ White\n• 🔵 Navy", nil
		}
		conv.Selections.Color = color
		conv.State = "SELECT_TYPE"
		return fmt.Sprintf("Great choice! %s it is. 👕\n\nNow, what style do you prefer?\n• Round Neck\n• Oversized", color), nil

	case "SELECT_TYPE":
		ttype := extractType(msg)
		if ttype == "" {
			return "Please choose a style:\n• Round Neck\n• Oversized", nil
		}
		conv.Selections.Type = ttype
		conv.State = "UPLOAD_DESIGN"
		return fmt.Sprintf("Perfect! %s style selected. 🎯\n\nNow please upload your design image using the upload button below. 📎", ttype), nil

	case "UPLOAD_DESIGN":
		if req.DesignImageURL != "" || conv.Selections.DesignImageURL != "" {
			if req.DesignImageURL != "" {
				conv.Selections.DesignImageURL = req.DesignImageURL
			}
			conv.State = "GENERATE_PREVIEW"

			// Get credits
			var user models.User
			h.db.Collection("users").FindOne(ctx, bson.M{"_id": userID}).Decode(&user)

			return fmt.Sprintf("Design uploaded! ✅\n\nYou have %d credits remaining. Generating a preview costs 1 credit.\n\nShall I generate a preview of your %s %s T-shirt with this design? (yes/no)", user.Credits, conv.Selections.Color, conv.Selections.Type), nil
		}
		return "Please upload your design image first using the upload button below. 📎", nil

	case "GENERATE_PREVIEW":
		if containsYes(msg) {
			// Call generate
			result, err := h.toolGeneratePreview(ctx, userID, conv)
			if err != nil {
				return fmt.Sprintf("Sorry, there was an error: %s. Please try again.", err.Error()), nil
			}
			conv.State = "PREVIEW_PENDING"
			return "Generating your preview... 🎨 This takes a few seconds. I'll show it to you once it's ready!",
				&ToolCallResult{Tool: "generate_preview", Result: result}
		}
		if containsNo(msg) {
			conv.State = "UPLOAD_DESIGN"
			return "No problem! You can upload a different design if you'd like. 📎", nil
		}
		return "Would you like me to generate a preview? (yes/no)", nil

	case "PREVIEW_PENDING":
		// Check job status
		if conv.Selections.JobID != "" {
			var job models.Job
			err := h.db.Collection("jobs").FindOne(ctx, bson.M{"_id": conv.Selections.JobID}).Decode(&job)
			if err == nil {
				if job.Status == "completed" && job.ResultImageURL != "" {
					conv.Selections.PreviewURL = job.ResultImageURL
					conv.State = "CONFIRM_ORDER"
					return fmt.Sprintf("Your preview is ready! 🎉\n\nHere's your %s %s T-shirt. Price: ₹499\n\nWould you like to order this? If yes, what size? (S, M, L, XL, XXL)", conv.Selections.Color, conv.Selections.Type),
						&ToolCallResult{Tool: "preview_ready", Result: map[string]string{"image_url": job.ResultImageURL}}
				} else if job.Status == "failed" {
					conv.State = "GENERATE_PREVIEW"
					return "Oops, the preview generation failed. 😟 Would you like to try again? (yes/no)", nil
				}
			}
		}
		return "Still generating your preview... ⏳ Please wait a moment and send me a message to check.", nil

	case "CONFIRM_ORDER":
		size := extractSize(msg)
		if size != "" {
			conv.Selections.Size = size
			conv.State = "COMPLETE"
			return fmt.Sprintf("Awesome! 🛒 Your order details:\n\n• Color: %s\n• Style: %s\n• Size: %s\n• Price: ₹499\n\nTo complete your order, click the 'Place Order' button below and fill in your shipping address!",
				conv.Selections.Color, conv.Selections.Type, size),
				&ToolCallResult{Tool: "order_ready", Result: map[string]interface{}{
					"color":       conv.Selections.Color,
					"type":        conv.Selections.Type,
					"size":        size,
					"preview_url": conv.Selections.PreviewURL,
					"price":       499,
				}}
		}
		if containsNo(msg) {
			conv.State = "SELECT_COLOR"
			conv.Selections = Selections{}
			return "No worries! Let's start fresh. What color T-shirt would you like?\n• ⚫ Black\n• ⚪ White\n• 🔵 Navy", nil
		}
		return "What size would you like? (S, M, L, XL, XXL)", nil

	case "COMPLETE":
		if containsYes(msg) || strings.Contains(msg, "new") || strings.Contains(msg, "another") || strings.Contains(msg, "start") {
			conv.State = "SELECT_COLOR"
			conv.Selections = Selections{}
			return "Let's design another T-shirt! 🎨\n\nWhat color would you like?\n• ⚫ Black\n• ⚪ White\n• 🔵 Navy", nil
		}
		return "Your order is ready! Click the 'Place Order' button to complete checkout. 🛒\n\nOr say 'start over' to design another T-shirt.", nil
	}

	conv.State = "START"
	return "Welcome to PrintMyTee! 🎨 Let's design your custom T-shirt.\n\nWhat color would you like?\n• ⚫ Black\n• ⚪ White\n• 🔵 Navy", nil
}

// processWithLLM uses OpenAI API with tool calling
func (h *Handler) processWithLLM(ctx context.Context, userID string, conv *Conversation, req ChatRequest) (string, *ToolCallResult) {
	messages := []LLMMessage{
		{Role: "system", Content: SystemPrompt},
	}

	// Add context about current selections
	if conv.Selections.Color != "" || conv.Selections.Type != "" {
		context := fmt.Sprintf("Current user selections - Color: %s, Type: %s, Design: %s, Size: %s",
			conv.Selections.Color, conv.Selections.Type,
			boolStr(conv.Selections.DesignImageURL != "", "uploaded", "not uploaded"),
			conv.Selections.Size)
		messages = append(messages, LLMMessage{Role: "system", Content: context})
	}

	// Add conversation history
	for _, m := range conv.Messages {
		messages = append(messages, LLMMessage{Role: m.Role, Content: m.Content})
	}

	tools := h.getToolDefinitions()

	llmReq := LLMRequest{
		Model:    "gpt-3.5-turbo",
		Messages: messages,
		Tools:    tools,
	}

	body, _ := json.Marshal(llmReq)
	httpReq, _ := http.NewRequestWithContext(ctx, "POST", "https://api.openai.com/v1/chat/completions", bytes.NewBuffer(body))
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+h.cfg.OpenAIKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		// Fallback to local
		return h.processLocal(ctx, userID, conv, strings.ToLower(req.Message), req)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	var llmResp LLMResponse
	if err := json.Unmarshal(respBody, &llmResp); err != nil || len(llmResp.Choices) == 0 {
		return h.processLocal(ctx, userID, conv, strings.ToLower(req.Message), req)
	}

	choice := llmResp.Choices[0].Message

	// Handle tool calls
	if len(choice.ToolCalls) > 0 {
		for _, tc := range choice.ToolCalls {
			result, err := h.executeToolCall(ctx, userID, conv, tc)
			if err != nil {
				return fmt.Sprintf("I tried to help but encountered an error: %s", err.Error()), nil
			}
			return choice.Content, &ToolCallResult{Tool: tc.Function.Name, Result: result}
		}
	}

	if choice.Content != "" {
		return choice.Content, nil
	}

	return h.processLocal(ctx, userID, conv, strings.ToLower(req.Message), req)
}

func (h *Handler) executeToolCall(ctx context.Context, userID string, conv *Conversation, tc LLMToolCall) (interface{}, error) {
	var args map[string]interface{}
	json.Unmarshal([]byte(tc.Function.Arguments), &args)

	switch tc.Function.Name {
	case "list_tshirt_options":
		return models.GetTshirtConfig(), nil

	case "get_user_credits":
		var user models.User
		err := h.db.Collection("users").FindOne(ctx, bson.M{"_id": userID}).Decode(&user)
		if err != nil {
			return nil, err
		}
		return map[string]int{"credits": user.Credits}, nil

	case "generate_preview":
		if color, ok := args["tshirt_color"].(string); ok {
			conv.Selections.Color = color
		}
		if ttype, ok := args["tshirt_type"].(string); ok {
			conv.Selections.Type = ttype
		}
		return h.toolGeneratePreview(ctx, userID, conv)

	case "create_order":
		if size, ok := args["size"].(string); ok {
			conv.Selections.Size = size
		}
		return map[string]interface{}{
			"color":       conv.Selections.Color,
			"type":        conv.Selections.Type,
			"size":        conv.Selections.Size,
			"preview_url": conv.Selections.PreviewURL,
			"price":       499,
		}, nil
	}

	return nil, fmt.Errorf("unknown tool: %s", tc.Function.Name)
}

func (h *Handler) toolGeneratePreview(ctx context.Context, userID string, conv *Conversation) (interface{}, error) {
	if conv.Selections.DesignImageURL == "" {
		return nil, fmt.Errorf("please upload a design image first")
	}

	// Check credits
	var user models.User
	err := h.db.Collection("users").FindOne(ctx, bson.M{"_id": userID}).Decode(&user)
	if err != nil {
		return nil, fmt.Errorf("user not found")
	}
	if user.Credits <= 0 {
		return nil, fmt.Errorf("no credits remaining. You've used your 2 free credits")
	}

	// Deduct credit
	result := h.db.Collection("users").FindOneAndUpdate(ctx,
		bson.M{"_id": userID, "credits": bson.M{"$gt": 0}},
		bson.M{"$inc": bson.M{"credits": -1}, "$set": bson.M{"updated_at": time.Now()}},
	)
	if result.Err() != nil {
		return nil, fmt.Errorf("insufficient credits")
	}

	// Create job
	job := models.Job{
		ID:             uuid.New().String(),
		UserID:         userID,
		Status:         "pending",
		TshirtColor:    conv.Selections.Color,
		TshirtType:     conv.Selections.Type,
		DesignImageURL: conv.Selections.DesignImageURL,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	_, err = h.db.Collection("jobs").InsertOne(ctx, job)
	if err != nil {
		// Refund
		h.db.Collection("users").UpdateOne(ctx, bson.M{"_id": userID}, bson.M{"$inc": bson.M{"credits": 1}})
		return nil, fmt.Errorf("failed to create job")
	}

	// Push to Redis queue
	jobData, _ := json.Marshal(job)
	h.rdb.LPush(ctx, "tshirt:job:queue", string(jobData))

	conv.Selections.JobID = job.ID

	return map[string]interface{}{
		"job_id":            job.ID,
		"remaining_credits": user.Credits - 1,
		"status":            "pending",
	}, nil
}

func (h *Handler) getToolDefinitions() []LLMTool {
	return []LLMTool{
		{
			Type: "function",
			Function: LLMFunction{
				Name:        "list_tshirt_options",
				Description: "List available T-shirt colors, types, and sizes",
				Parameters: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{},
				},
			},
		},
		{
			Type: "function",
			Function: LLMFunction{
				Name:        "get_user_credits",
				Description: "Get the user's remaining AI generation credits",
				Parameters: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{},
				},
			},
		},
		{
			Type: "function",
			Function: LLMFunction{
				Name:        "generate_preview",
				Description: "Generate a T-shirt preview with the user's design. Requires color, type, and uploaded design.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"tshirt_color": map[string]string{"type": "string", "description": "Color: Black, White, or Navy"},
						"tshirt_type":  map[string]string{"type": "string", "description": "Type: round-neck or oversized"},
					},
					"required": []string{"tshirt_color", "tshirt_type"},
				},
			},
		},
		{
			Type: "function",
			Function: LLMFunction{
				Name:        "create_order",
				Description: "Create an order for the T-shirt",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"size": map[string]string{"type": "string", "description": "Size: S, M, L, XL, or XXL"},
					},
					"required": []string{"size"},
				},
			},
		},
	}
}

func (h *Handler) getOrCreateConversation(ctx context.Context, userID string) *Conversation {
	var conv Conversation
	err := h.db.Collection("conversations").FindOne(ctx,
		bson.M{"user_id": userID},
		options.FindOne().SetSort(bson.M{"created_at": -1}),
	).Decode(&conv)

	if err != nil {
		conv = Conversation{
			ID:             uuid.New().String(),
			UserID:         userID,
			State:          "START",
			Messages:       []ConversationMsg{},
			Selections:     Selections{},
			LastActivityAt: time.Now(),
			CreatedAt:      time.Now(),
		}
		h.db.Collection("conversations").InsertOne(ctx, conv)
	}

	return &conv
}

func (h *Handler) saveConversation(ctx context.Context, conv *Conversation) {
	h.db.Collection("conversations").UpdateOne(ctx,
		bson.M{"_id": conv.ID},
		bson.M{"$set": bson.M{
			"state":            conv.State,
			"messages":         conv.Messages,
			"selections":       conv.Selections,
			"last_activity_at": conv.LastActivityAt,
		}},
	)
}

// Helpers
func extractColor(msg string) string {
	msg = strings.ToLower(msg)
	if strings.Contains(msg, "black") {
		return "Black"
	}
	if strings.Contains(msg, "white") {
		return "White"
	}
	if strings.Contains(msg, "navy") || strings.Contains(msg, "blue") {
		return "Navy"
	}
	return ""
}

func extractType(msg string) string {
	msg = strings.ToLower(msg)
	if strings.Contains(msg, "oversized") || strings.Contains(msg, "over") {
		return "oversized"
	}
	if strings.Contains(msg, "round") || strings.Contains(msg, "regular") || strings.Contains(msg, "normal") {
		return "round-neck"
	}
	return ""
}

func extractSize(msg string) string {
	msg = strings.ToUpper(strings.TrimSpace(msg))
	sizes := []string{"XXL", "XL", "S", "M", "L"}
	for _, s := range sizes {
		if strings.Contains(msg, s) {
			return s
		}
	}
	return ""
}

func containsYes(msg string) bool {
	msg = strings.ToLower(msg)
	return strings.Contains(msg, "yes") || strings.Contains(msg, "yeah") || strings.Contains(msg, "sure") || strings.Contains(msg, "ok") || strings.Contains(msg, "go ahead") || strings.Contains(msg, "generate") || msg == "y"
}

func containsNo(msg string) bool {
	msg = strings.ToLower(msg)
	return strings.Contains(msg, "no") || strings.Contains(msg, "nah") || strings.Contains(msg, "nope") || msg == "n"
}

func boolStr(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
