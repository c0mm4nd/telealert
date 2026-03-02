#!/bin/bash

# Reset Telegram Bot Webhook

set -e

# Color codes
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

# Load .env file
if [ -f .env ]; then
    export $(cat .env | grep -v '^#' | xargs)
fi

if [ -z "$TELEGRAM_BOT_TOKEN" ]; then
    echo "❌ TELEGRAM_BOT_TOKEN not set"
    echo "Please set it in .env file or export it as environment variable"
    exit 1
fi

echo -e "${YELLOW}🔄 Resetting Telegram webhook...${NC}"

# Delete webhook
curl -s "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/deleteWebhook?drop_pending_updates=true" | jq .

echo ""
echo -e "${YELLOW}📊 Current webhook info:${NC}"
curl -s "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/getWebhookInfo" | jq .

echo ""
echo -e "${GREEN}✅ Telegram bot reset complete${NC}"
echo "You can now start TeleAlert with ./scripts/start.sh"
