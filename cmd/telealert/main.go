package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/c0mm4nd/telealert/internal/alert"
	"github.com/c0mm4nd/telealert/internal/bot"
	"github.com/c0mm4nd/telealert/internal/chain"
	"github.com/c0mm4nd/telealert/internal/config"
	"github.com/c0mm4nd/telealert/internal/monitor"
	"github.com/c0mm4nd/telealert/internal/storage"
	"github.com/c0mm4nd/telealert/pkg/logger"
	"github.com/joho/godotenv"
	"go.uber.org/zap"
)

func main() {
	// Load .env file if it exists (ignore error if not found)
	_ = godotenv.Load()

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Initialize logger
	log := logger.New(cfg.Logging)
	defer log.Sync()

	log.Info("Starting TeleAlert",
		zap.String("version", cfg.App.Version),
		zap.String("environment", cfg.App.Environment),
	)

	// Initialize database
	db, err := storage.NewDB(cfg.Database.Path)
	if err != nil {
		log.Fatal("Failed to initialize database", zap.Error(err))
	}
	defer db.Close()

	log.Info("Database connected", zap.String("path", cfg.Database.Path))

	// Run migrations
	if err := db.Migrate(); err != nil {
		log.Fatal("Failed to run migrations", zap.Error(err))
	}
	log.Info("Database migrations completed")

	// Load and upsert chain configurations
	chains, err := config.LoadChains("configs/chains.yaml")
	if err != nil {
		log.Warn("Failed to load chain configs", zap.Error(err))
	} else {
		for _, chain := range chains {
			if err := db.UpsertChain(chain); err != nil {
				log.Warn("Failed to upsert chain", zap.String("chain", chain.Name), zap.Error(err))
			} else {
				log.Info("Chain configured", zap.String("chain", chain.Name), zap.Int64("chain_id", chain.ChainID))
			}
		}
	}

	// Initialize Chain Manager
	chainMgr, err := chain.NewManager(chains, log.Logger)
	if err != nil {
		log.Fatal("Failed to initialize chain manager", zap.Error(err))
	}
	defer chainMgr.Close()
	log.Info("Chain manager initialized")

	// Initialize Alert System
	alertQueue := alert.NewQueue(cfg.Alert.QueueSize)
	throttler := alert.NewThrottler(db, cfg.Alert.DedupWindow, cfg.Alert.MaxAlertsPerUserPerMinute)
	alerter := alert.NewAlerter(alertQueue, throttler, db, log.Logger)
	log.Info("Alert system initialized")

	// Initialize Monitor Manager
	monitorMgr := monitor.NewManager(db, chainMgr, alertQueue, log.Logger)
	log.Info("Monitor manager initialized")

	// Initialize Telegram Bot
	if cfg.Telegram.BotToken == "" {
		log.Warn("Telegram bot token not configured, bot will not start")
		log.Warn("Set TELEGRAM_BOT_TOKEN environment variable to enable bot")
	} else {
		telegramBot, err := bot.New(cfg.Telegram.BotToken, db, monitorMgr, log.Logger)
		if err != nil {
			log.Fatal("Failed to initialize Telegram bot", zap.Error(err))
		}

		// Set bot as alert sender
		alerter.SetSender(telegramBot)
		log.Info("Telegram bot initialized")

		// Create context for graceful shutdown
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		// Start services
		go alerter.Start(ctx)
		go monitorMgr.Start(ctx)
		go telegramBot.Start(ctx)

		log.Info("All services started")
		log.Info("TeleAlert is ready to receive commands")

		// Wait for shutdown signal
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan

		log.Info("Shutdown signal received, gracefully shutting down...")
		cancel()

		// Wait for services to shutdown
		monitorMgr.Stop()
		monitorMgr.Wait()
		alerter.Stop()
		alerter.Wait()
		telegramBot.Stop()
		telegramBot.Wait()

		log.Info("Shutdown complete")
		return
	}

	// If no bot token, just wait for shutdown
	log.Warn("Running in no-bot mode, press Ctrl+C to exit")
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan
	log.Info("Shutdown complete")
}
