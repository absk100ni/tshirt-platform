# 🎽 PrintMyTee — AI-Powered Custom T-shirt Platform

A production-ready MVP for an AI-powered custom T-shirt e-commerce platform. Users can select T-shirt attributes, upload designs, generate AI previews, and place orders.

## 🏗 Architecture

```
Frontend (React + TS + Tailwind)
    → Go Backend (REST API Gateway, Gin)
        → Redis Queue
        → Worker (Go)
            → Python AI Service (FastAPI)
        → MongoDB
        → S3/Local Storage
```

## 🚀 Quick Start

### Prerequisites
- Go 1.22+ (`brew install go`)
- Node 20+ (`brew install node`)
- Python 3.11+ (with Pillow: `pip install -r ai-service/requirements.txt`)
- MongoDB (`brew install mongodb-community && brew services start mongodb-community`)
- Redis (`brew install redis && brew services start redis`)

### Option 1: One-command startup (Recommended)

```bash
cd tshirt-platform
chmod +x start-dev.sh
./start-dev.sh
```

This builds and starts **all 3 backend services** (API, Worker, AI) in background.
Then in another terminal start the frontend:

```bash
cd frontend
npm install
npm run dev
```

### Option 2: Start each service manually (4 terminals)

**Terminal 1 — AI Service (Python, port 8000):**
```bash
cd ai-service
pip install -r requirements.txt
uvicorn main:app --host 0.0.0.0 --port 8000
```

**Terminal 2 — API Server (Go, port 8080):**
```bash
cd backend
go mod tidy
MONGO_URI="mongodb://localhost:27017/tshirt_platform" go run ./cmd/api/ -mode=api
```

**Terminal 3 — Worker (Go, processes AI jobs from Redis queue):**
```bash
cd backend
MONGO_URI="mongodb://localhost:27017/tshirt_platform" go run ./cmd/api/ -mode=worker
```

**Terminal 4 — Frontend (React, port 5173):**
```bash
cd frontend
npm install
npm run dev
```

> ⚠️ **All 3 backend services must be running** for preview generation to work:
> - API server → accepts requests, creates jobs
> - Worker → picks jobs from Redis, calls AI service
> - AI service → generates T-shirt mockup images

### Option 3: Docker Compose

```bash
cp .env.example .env
docker-compose up --build
```

Services will be available at:
| Service | URL |
|---------|-----|
| Frontend | http://localhost:3000 |
| API | http://localhost:8080 |
| AI Service | http://localhost:8000 |

### Stop all services

```bash
pkill -f tshirt-server; pkill -f "uvicorn main:app"; pkill -f "go run"
# Or stop homebrew services:
brew services stop redis
brew services stop mongodb-community
```

## 📡 API Reference

### Authentication
| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/api/v1/auth/send-otp` | Send OTP to phone |
| POST | `/api/v1/auth/verify-otp` | Verify OTP, get JWT |

### User
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| GET | `/api/v1/user` | ✅ | Get profile |
| GET | `/api/v1/user/credits` | ✅ | Get credits |
| GET | `/api/v1/config` | ❌ | T-shirt config |

### AI Generation
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| POST | `/api/v1/upload` | ✅ | Upload design image |
| POST | `/api/v1/generate` | ✅ | Create generation job (costs 1 credit) |
| GET | `/api/v1/job/:id` | ✅ | Get job status |
| GET | `/api/v1/jobs` | ✅ | List user's jobs |

### Orders
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| POST | `/api/v1/order` | ✅ | Create order |
| GET | `/api/v1/order/:id` | ✅ | Get order |
| GET | `/api/v1/orders` | ✅ | List orders |

### Payments
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| POST | `/api/v1/payment/create` | ✅ | Initiate payment |
| POST | `/api/v1/payment/verify` | ✅ | Verify payment |
| POST | `/api/v1/payment/webhook` | ❌ | Razorpay webhook |

### Admin
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| GET | `/api/v1/admin/users` | 🔒 | List all users |
| GET | `/api/v1/admin/orders` | 🔒 | List all orders |
| PUT | `/api/v1/admin/order/:id/status` | 🔒 | Update order status |

## 🗂 Project Structure

```
tshirt-platform/
├── backend/                    # Go API + Worker
│   ├── cmd/api/main.go        # Entry point (api + worker modes)
│   ├── internal/
│   │   ├── auth/              # OTP login, JWT
│   │   ├── config/            # Environment config
│   │   ├── job/               # AI generation jobs
│   │   ├── middleware/        # Auth, rate limiting
│   │   ├── models/            # Data models
│   │   ├── order/             # Order management
│   │   ├── payment/           # Razorpay integration
│   │   └── queue/             # Redis job worker
│   ├── Dockerfile
│   └── go.mod
├── ai-service/                 # Python AI Service
│   ├── main.py                # FastAPI app
│   ├── services/
│   │   ├── compositor.py      # T-shirt mockup generation
│   │   └── storage.py         # File storage (local/S3)
│   ├── Dockerfile
│   └── requirements.txt
├── frontend/                   # React SPA
│   ├── src/
│   │   ├── components/        # Reusable UI components
│   │   ├── pages/             # Page components
│   │   ├── services/api.ts    # API client (Axios)
│   │   ├── store/useStore.ts  # Zustand state
│   │   └── types/             # TypeScript types
│   ├── Dockerfile
│   └── nginx.conf
├── docker-compose.yml
└── README.md
```

## 🔑 Core Features

### Credit System
- New users get **2 free credits**
- Each AI generation costs **1 credit**
- Credits deducted **before** processing (prevents abuse)
- Credits refunded on AI failure

### Async Job Pipeline
1. User submits generation request → credit deducted
2. Job pushed to **Redis queue**
3. **Worker** picks up job, calls AI service
4. AI service generates mockup image
5. Result stored, job marked complete
6. Frontend polls for completion

### Security
- JWT authentication on all protected routes
- Per-IP rate limiting (60/min global)
- Per-user rate limiting (5/min for AI)
- Image upload validation (type, size)
- CORS configured
- Webhook signature verification

## 🔧 Configuration

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `8080` | API server port |
| `MONGO_URI` | `mongodb://localhost:27017` | MongoDB connection |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `JWT_SECRET` | `dev-secret-key` | JWT signing key |
| `AI_SERVICE_URL` | `http://localhost:8000` | AI service URL |
| `OTP_SERVICE` | `mock` | OTP provider (mock/production) |
| `RAZORPAY_KEY_ID` | — | Razorpay key |
| `RAZORPAY_KEY_SECRET` | — | Razorpay secret |

### Dev Mode
- OTP is always `123456` when `OTP_SERVICE=mock`
- OTP is included in API response
- Payment is simulated (no Razorpay needed)

## 📱 Mobile-First Design
- Responsive UI optimized for Tier 2/3 India users
- Bottom navigation for mobile
- Touch-friendly controls
- Minimal JS bundle with code splitting
- Gzip compression via nginx
- Image compression on upload

## 🧪 Testing

```bash
# Test auth flow
curl -X POST http://localhost:8080/api/v1/auth/send-otp \
  -H "Content-Type: application/json" \
  -d '{"phone": "9876543210"}'

curl -X POST http://localhost:8080/api/v1/auth/verify-otp \
  -H "Content-Type: application/json" \
  -d '{"phone": "9876543210", "code": "123456"}'

# Test health
curl http://localhost:8080/health
curl http://localhost:8000/health
```

## 🚢 Deployment

### Production Checklist
- [ ] Change `JWT_SECRET` to a strong random value
- [ ] Set `OTP_SERVICE` to production SMS provider
- [ ] Configure Razorpay credentials
- [ ] Set up MongoDB Atlas
- [ ] Configure S3/R2 for image storage
- [ ] Set up Cloudflare CDN
- [ ] Enable HTTPS
- [ ] Set `ENVIRONMENT=production`

## 📄 License

MIT
