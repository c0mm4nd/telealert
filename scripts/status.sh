#!/bin/bash

# TeleAlert Status Script

# Color codes
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

PID_FILE="/tmp/telealert.pid"
LOG_FILE="./logs/telealert.log"

echo -e "${BLUE}📊 TeleAlert Status${NC}"
echo "===================="

# Check PID file
if [ -f "$PID_FILE" ]; then
    PID=$(cat "$PID_FILE")
    if ps -p "$PID" > /dev/null 2>&1; then
        echo -e "${GREEN}✅ Status: Running${NC}"
        echo "   PID: $PID"

        # Show uptime
        START_TIME=$(ps -p "$PID" -o lstart=)
        echo "   Started: $START_TIME"

        # Show memory usage
        MEM=$(ps -p "$PID" -o rss= | awk '{printf "%.1f MB", $1/1024}')
        echo "   Memory: $MEM"

        # Show CPU usage
        CPU=$(ps -p "$PID" -o %cpu=)
        echo "   CPU: ${CPU}%"
    else
        echo -e "${RED}❌ Status: Not running${NC}"
        echo "   (stale PID file exists)"
    fi
else
    echo -e "${RED}❌ Status: Not running${NC}"
fi

echo ""
echo -e "${YELLOW}📋 Recent Logs:${NC}"
if [ -f "$LOG_FILE" ]; then
    tail -n 10 "$LOG_FILE" | jq -r 'select(.level=="info" or .level=="warn" or .level=="error" or .level=="fatal") | "\(.ts) [\(.level | ascii_upcase)] \(.msg)"' 2>/dev/null || tail -n 10 "$LOG_FILE"
else
    echo "No log file found"
fi

echo ""
echo "Commands:"
echo "  Start:  ./scripts/start.sh"
echo "  Stop:   ./scripts/stop.sh"
echo "  Logs:   tail -f $LOG_FILE"
