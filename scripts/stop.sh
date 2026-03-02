#!/bin/bash

# TeleAlert Stop Script

set -e

# Color codes
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

PID_FILE="/tmp/telealert.pid"

echo -e "${YELLOW}🛑 Stopping TeleAlert...${NC}"

# Check PID file
if [ -f "$PID_FILE" ]; then
    PID=$(cat "$PID_FILE")
    if ps -p "$PID" > /dev/null 2>&1; then
        kill $PID
        echo "Waiting for graceful shutdown..."

        # Wait up to 10 seconds for graceful shutdown
        for i in {1..10}; do
            if ! ps -p "$PID" > /dev/null 2>&1; then
                break
            fi
            sleep 1
        done

        # Force kill if still running
        if ps -p "$PID" > /dev/null 2>&1; then
            echo -e "${RED}Force killing process...${NC}"
            kill -9 $PID 2>/dev/null || true
        fi

        rm -f "$PID_FILE"
        echo -e "${GREEN}✅ TeleAlert stopped${NC}"
    else
        echo -e "${YELLOW}Process not running (stale PID file)${NC}"
        rm -f "$PID_FILE"
    fi
else
    echo "No PID file found"
fi

# Clean up any remaining processes
pkill -f "telealert" 2>/dev/null || true
pkill -f "go run cmd/telealert/main.go" 2>/dev/null || true

echo -e "${GREEN}✅ All TeleAlert processes stopped${NC}"
