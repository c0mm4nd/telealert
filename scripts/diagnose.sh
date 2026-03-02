#!/bin/bash

# Diagnostic script for Telegram bot conflicts

# Color codes
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

echo -e "${BLUE}🔍 TeleAlert Diagnostic Report${NC}"
echo "================================"
echo ""

# Load .env
if [ -f .env ]; then
    export $(cat .env | grep -v '^#' | xargs)
fi

# 1. Check Bot Token
echo -e "${YELLOW}1. Bot Token Status:${NC}"
if [ -n "$TELEGRAM_BOT_TOKEN" ]; then
    TOKEN_PREFIX=$(echo "$TELEGRAM_BOT_TOKEN" | cut -d: -f1)
    echo "   ✓ Token loaded: ${TOKEN_PREFIX}:***"

    # Get bot info
    BOT_INFO=$(curl -s "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/getMe")
    BOT_USERNAME=$(echo "$BOT_INFO" | jq -r '.result.username // "N/A"')
    echo "   Bot username: @$BOT_USERNAME"
else
    echo -e "   ${RED}✗ No token found${NC}"
fi
echo ""

# 2. Check running processes
echo -e "${YELLOW}2. Running Processes:${NC}"
TELEALERT_PROCS=$(pgrep -fl telealert | wc -l | tr -d ' ')
echo "   telealert processes: $TELEALERT_PROCS"
if [ "$TELEALERT_PROCS" -gt 0 ]; then
    pgrep -fl telealert | sed 's/^/   /'
fi
echo ""

# 3. Check webhook status
echo -e "${YELLOW}3. Telegram Webhook Status:${NC}"
if [ -n "$TELEGRAM_BOT_TOKEN" ]; then
    WEBHOOK_INFO=$(curl -s "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/getWebhookInfo")
    WEBHOOK_URL=$(echo "$WEBHOOK_INFO" | jq -r '.result.url')
    PENDING_UPDATES=$(echo "$WEBHOOK_INFO" | jq -r '.result.pending_update_count')

    if [ "$WEBHOOK_URL" = "" ] || [ "$WEBHOOK_URL" = "null" ]; then
        echo -e "   ${GREEN}✓ No webhook configured (correct for long polling)${NC}"
    else
        echo -e "   ${RED}✗ Webhook is set: $WEBHOOK_URL${NC}"
        echo -e "   ${YELLOW}  This causes conflicts! Run: ./scripts/reset-telegram.sh${NC}"
    fi
    echo "   Pending updates: $PENDING_UPDATES"
fi
echo ""

# 4. Check recent updates
echo -e "${YELLOW}4. Recent Bot Activity:${NC}"
if [ -n "$TELEGRAM_BOT_TOKEN" ]; then
    UPDATES=$(curl -s "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/getUpdates?limit=1")
    UPDATE_COUNT=$(echo "$UPDATES" | jq '.result | length')
    echo "   Recent update count: $UPDATE_COUNT"
fi
echo ""

# 5. Check PID file
echo -e "${YELLOW}5. PID File Status:${NC}"
PID_FILE="/tmp/telealert.pid"
if [ -f "$PID_FILE" ]; then
    PID=$(cat "$PID_FILE")
    echo "   PID file exists: $PID"
    if ps -p "$PID" > /dev/null 2>&1; then
        echo -e "   ${GREEN}✓ Process is running${NC}"
    else
        echo -e "   ${RED}✗ Process not found (stale PID)${NC}"
    fi
else
    echo "   No PID file"
fi
echo ""

# 6. Check log for errors
echo -e "${YELLOW}6. Recent Log Errors:${NC}"
if [ -f "./logs/telealert.log" ]; then
    CONFLICT_COUNT=$(grep -c "Conflict:" ./logs/telealert.log 2>/dev/null || echo 0)
    echo "   Total conflict errors: $CONFLICT_COUNT"
    echo "   Last 3 log entries:"
    tail -3 ./logs/telealert.log | jq -r '"\(.ts) [\(.level | ascii_upcase)] \(.msg)"' 2>/dev/null || tail -3 ./logs/telealert.log
else
    echo "   No log file found"
fi
echo ""

# 7. Recommendations
echo -e "${BLUE}📋 Recommendations:${NC}"
if [ "$TELEALERT_PROCS" -gt 1 ]; then
    echo -e "   ${RED}• Multiple instances detected! Stop all: ./scripts/stop.sh${NC}"
elif [ "$WEBHOOK_URL" != "" ] && [ "$WEBHOOK_URL" != "null" ]; then
    echo -e "   ${YELLOW}• Webhook is set. Reset it: ./scripts/reset-telegram.sh${NC}"
elif [ "$CONFLICT_COUNT" -gt 5 ]; then
    echo -e "   ${YELLOW}• Persistent conflicts detected. Possible causes:${NC}"
    echo "     - Another bot instance running elsewhere (another computer, server, etc.)"
    echo "     - Wait 2-3 minutes for Telegram's long-polling to timeout"
    echo "     - Check if you're testing this bot in BotFather or another client"
else
    echo -e "   ${GREEN}• System looks normal. Conflicts should resolve in 1-2 minutes.${NC}"
fi
echo ""
