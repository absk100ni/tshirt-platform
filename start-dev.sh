#!/bin/bash
# Start all services for local development
# Usage: ./start-dev.sh

echo "🚀 Starting PrintMyTee development services..."

# Kill existing processes (force kill by port + name)
lsof -i :8080 -t 2>/dev/null | xargs kill -9 2>/dev/null || true
lsof -i :8000 -t 2>/dev/null | xargs kill -9 2>/dev/null || true
pkill -9 -f "tshirt-server" 2>/dev/null || true
pkill -9 -f "uvicorn" 2>/dev/null || true
pkill -9 -f "go run" 2>/dev/null || true
sleep 2

cd "$(dirname "$0")"
ROOT=$(pwd)

# Load .env file if it exists
if [ -f "$ROOT/.env" ]; then
    echo "📄 Loading .env file..."
    set -a
    source "$ROOT/.env"
    set +a
fi

# Show key config
echo "   REPLICATE_API_TOKEN: $(test -n "$REPLICATE_API_TOKEN" && echo 'SET ✅' || echo 'NOT SET (local rendering only)')"

# Build Go backend
echo "📦 Building backend..."
cd "$ROOT/backend"
go build -o /tmp/tshirt-server ./cmd/api/
if [ $? -ne 0 ]; then
    echo "❌ Backend build failed!"
    exit 1
fi
echo "✅ Backend built"

# Start AI service (Python)
echo "🤖 Starting AI service on :8000..."
cd "$ROOT/ai-service"
uvicorn main:app --host 0.0.0.0 --port 8000 > /tmp/ai-service.log 2>&1 &
AI_PID=$!
echo "   PID: $AI_PID"

# Start API server (Go)
echo "🌐 Starting API server on :8080..."
MONGO_URI="mongodb://localhost:27017/tshirt_platform" /tmp/tshirt-server -mode=api > /tmp/api-server.log 2>&1 &
API_PID=$!
echo "   PID: $API_PID"

# Start Worker (Go)
echo "⚙️  Starting worker..."
MONGO_URI="mongodb://localhost:27017/tshirt_platform" /tmp/tshirt-server -mode=worker > /tmp/worker.log 2>&1 &
WORKER_PID=$!
echo "   PID: $WORKER_PID"

# Health checks with retry
echo ""
echo "🔍 Waiting for services to start..."

for i in 1 2 3 4 5 6 7 8 9 10; do
    API_OK=$(curl -s --max-time 2 http://localhost:8080/health 2>/dev/null | grep -c "ok")
    AI_OK=$(curl -s --max-time 2 http://localhost:8000/health 2>/dev/null | grep -c "ok")
    if [ "$API_OK" = "1" ] && [ "$AI_OK" = "1" ]; then
        break
    fi
    echo "   Attempt $i/10..."
    sleep 2
done

echo ""
API_STATUS=$(curl -s --max-time 2 http://localhost:8080/health 2>/dev/null)
AI_STATUS=$(curl -s --max-time 2 http://localhost:8000/health 2>/dev/null)

if echo "$API_STATUS" | grep -q "ok"; then
    echo "  ✅ API:    http://localhost:8080"
else
    echo "  ❌ API:    FAILED (check: tail -f /tmp/api-server.log)"
fi

if echo "$AI_STATUS" | grep -q "ok"; then
    echo "  ✅ AI:     http://localhost:8000"
else
    echo "  ❌ AI:     FAILED (check: tail -f /tmp/ai-service.log)"
fi

echo "  ✅ Worker: running (PID $WORKER_PID)"
echo ""
echo "📋 Next: Start frontend in another terminal:"
echo "  cd frontend && npm run dev"
echo ""
echo "📋 Logs:"
echo "  tail -f /tmp/api-server.log"
echo "  tail -f /tmp/ai-service.log"
echo "  tail -f /tmp/worker.log"
echo ""
echo "🛑 To stop: pkill -f tshirt-server; pkill -f 'uvicorn main:app'"
echo ""
echo "Press Ctrl+C to stop all services..."

trap "echo ''; echo 'Stopping...'; kill $AI_PID $API_PID $WORKER_PID 2>/dev/null; echo 'Done.'" EXIT
wait
