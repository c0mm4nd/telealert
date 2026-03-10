package storage_test

import (
	"testing"
	"time"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/c0mm4nd/telealert/internal/testutil"
)

func TestMonitorConfigPersistsQueryCount(t *testing.T) {
	db := testutil.NewTestDB(t)
	chainInfo := testutil.LoadChain(t, 1)
	testutil.SeedChain(t, db, chainInfo)
	user := testutil.SeedUser(t, db, time.Now().UnixNano())

	lastQueryAt := time.Date(2026, 3, 10, 6, 0, 0, 0, time.UTC)

	config := &models.MonitorConfig{
		UserID:             user.ID,
		ChainID:            chainInfo.ChainID,
		MonitorType:        string(models.MonitorTypeState),
		Name:               "query count persistence",
		TargetAddress:      "0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48",
		MethodSignature:    "totalSupply()",
		MethodABI:          "[{\"inputs\":[],\"name\":\"totalSupply\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"}]",
		MethodFrom:         "0x000000000000000000000000000000000000dEaD",
		MethodValue:        "123",
		ReturnType:         "uint256",
		ThresholdCondition: string(models.ThresholdAbove),
		BalanceThreshold:   "1",
		CheckInterval:      60,
		QueryCount:         2,
		LastQueryAt:        &lastQueryAt,
		LastError:          "rpc timeout example",
		IsActive:           true,
	}

	if err := db.CreateMonitorConfig(config); err != nil {
		t.Fatalf("create monitor config: %v", err)
	}

	created, err := db.GetMonitorConfig(config.ID)
	if err != nil {
		t.Fatalf("get created monitor config: %v", err)
	}
	if created.QueryCount != 2 {
		t.Fatalf("expected created query count 2, got %d", created.QueryCount)
	}
	if created.LastQueryAt == nil || created.LastQueryAt.Unix() != lastQueryAt.Unix() {
		t.Fatalf("expected created last query time %v, got %v", lastQueryAt, created.LastQueryAt)
	}
	if created.LastError != "rpc timeout example" {
		t.Fatalf("expected created last error to persist, got %q", created.LastError)
	}
	if created.MethodFrom != config.MethodFrom || created.MethodValue != config.MethodValue {
		t.Fatalf("expected created call context to persist, got from=%q value=%q", created.MethodFrom, created.MethodValue)
	}

	updatedLastQueryAt := lastQueryAt.Add(15 * time.Minute)
	config.QueryCount = 9
	config.LastQueryAt = &updatedLastQueryAt
	config.LastError = ""
	config.MethodFrom = ""
	config.MethodValue = "456"
	if err := db.UpdateMonitorConfig(config); err != nil {
		t.Fatalf("update monitor config: %v", err)
	}

	updated, err := db.GetMonitorConfig(config.ID)
	if err != nil {
		t.Fatalf("get updated monitor config: %v", err)
	}
	if updated.QueryCount != 9 {
		t.Fatalf("expected updated query count 9, got %d", updated.QueryCount)
	}
	if updated.LastQueryAt == nil || updated.LastQueryAt.Unix() != updatedLastQueryAt.Unix() {
		t.Fatalf("expected updated last query time %v, got %v", updatedLastQueryAt, updated.LastQueryAt)
	}
	if updated.LastError != "" {
		t.Fatalf("expected updated last error to be cleared, got %q", updated.LastError)
	}
	if updated.MethodFrom != "" || updated.MethodValue != "456" {
		t.Fatalf("expected updated call context to persist, got from=%q value=%q", updated.MethodFrom, updated.MethodValue)
	}
}
