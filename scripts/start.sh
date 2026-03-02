#!/bin/bash

# TeleAlert Start Script

set -e

# Color codes
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

PID_FILE="/tmp/telealert.pid"
LOG_FILE="./logs/telealert.log"

# Create logs directory if not exists
mkdir -p ./logs

# Check if already running
if [ -f "$PID_FILE" ]; then
    PID=$(cat "$PID_FILE")
    if ps -p "$PID" > /dev/null 2>&1; then
        echo -e "${RED}❌ TeleAlert is already running (PID: $PID)${NC}"
        echo "Use './scripts/stop.sh' to stop it first"
        exit 1
    else
        # Stale PID file, remove it
        rm -f "$PID_FILE"
    fi
fi

# Kill any existing telealert processes
echo "Cleaning up any existing processes..."
pkill -f "telealert" 2>/dev/null || true
pkill -f "go run cmd/telealert/main.go" 2>/dev/null || true
sleep 2

echo -e "${GREEN}🚀 Starting TeleAlert...${NC}"

# Check if binary exists, otherwise use go run
if [ -f "./telealert" ]; then
    echo "Using compiled binary"
    nohup ./telealert > "$LOG_FILE" 2>&1 &
    PID=$!
else
    echo "Using go run (slower startup)"
    nohup go run cmd/telealert/main.go > "$LOG_FILE" 2>&1 &
    PID=$!
fi

echo $PID > "$PID_FILE"

# Wait a bit and check if it's still running
sleep 3
if ps -p "$PID" > /dev/null 2>&1; then
    echo -e "${GREEN}✅ TeleAlert started successfully (PID: $PID)${NC}"
    echo -e "📋 Logs: tail -f $LOG_FILE"
    echo -e "🛑 Stop: ./scripts/stop.sh"

    # Show last few log lines
    echo ""
    echo -e "${YELLOW}Recent logs:${NC}"
    tail -n 5 "$LOG_FILE"
else
    echo -e "${RED}❌ Failed to start TeleAlert${NC}"
    echo "Check logs: cat $LOG_FILE"
    rm -f "$PID_FILE"
    exit 1
fi
