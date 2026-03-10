package testutil

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/c0mm4nd/telealert/internal/chain"
	"github.com/c0mm4nd/telealert/internal/config"
	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/storage"
	"go.uber.org/zap"
)

func RepoRoot(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to resolve caller path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(filename), "..", ".."))
}

func NewTestDB(t *testing.T) *storage.DB {
	t.Helper()

	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "telealert-test.db")
	db, err := storage.NewDB(dbPath)
	if err != nil {
		t.Fatalf("create db: %v", err)
	}
	for _, name := range []string{
		"001_init.sql",
		"002_add_indexes.sql",
		"003_extend_state_monitoring.sql",
		"004_add_query_plan.sql",
		"005_add_monitor_query_count.sql",
		"006_add_monitor_runtime_fields.sql",
		"007_add_state_call_context.sql",
	} {
		path := filepath.Join(RepoRoot(t), "migrations", name)
		content, err := os.ReadFile(path)
		if err != nil {
			_ = db.Close()
			t.Fatalf("read migration %s: %v", name, err)
		}
		if _, err := db.Conn().Exec(string(content)); err != nil {
			_ = db.Close()
			t.Fatalf("exec migration %s: %v", name, err)
		}
	}

	t.Cleanup(func() {
		_ = db.Close()
	})

	return db
}

func LoadChain(t *testing.T, chainID int64) *models.Chain {
	t.Helper()

	chains, err := config.LoadChains(filepath.Join(RepoRoot(t), "configs", "chains.yaml"))
	if err != nil {
		t.Fatalf("load chains: %v", err)
	}
	for _, item := range chains {
		if item.ChainID == chainID {
			return item
		}
	}
	t.Fatalf("chain %d not found in config", chainID)
	return nil
}

func NewRealChainManager(t *testing.T, chains ...*models.Chain) *chain.Manager {
	t.Helper()

	manager, err := chain.NewManager(chains, zap.NewNop())
	if err != nil {
		t.Fatalf("create chain manager: %v", err)
	}
	t.Cleanup(manager.Close)
	return manager
}

func SeedChain(t *testing.T, db *storage.DB, chain *models.Chain) {
	t.Helper()
	if err := db.UpsertChain(chain); err != nil {
		t.Fatalf("upsert chain: %v", err)
	}
}

func SeedUser(t *testing.T, db *storage.DB, telegramID int64) *models.User {
	t.Helper()
	user := &models.User{
		TelegramID:   telegramID,
		Username:     "telealert_test_user",
		FirstName:    "TeleAlert",
		LastName:     "Test",
		LanguageCode: "zh-CN",
		IsActive:     true,
	}
	if err := db.CreateUser(user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return user
}
