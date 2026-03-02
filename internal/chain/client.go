package chain

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/pkg/errors"
	"go.uber.org/zap"
)

// Client represents a blockchain RPC client with failover support
type Client struct {
	chainID    int64
	rpcURLs    []string
	wsURLs     []string
	currentIdx int
	client     *ethclient.Client
	mu         sync.RWMutex
	log        *zap.Logger

	// Connection settings
	timeout    time.Duration
	maxRetries int
	backoff    time.Duration
}

// NewClient creates a new blockchain client with failover
func NewClient(chainID int64, rpcURLs, wsURLs []string, log *zap.Logger) (*Client, error) {
	if len(rpcURLs) == 0 {
		return nil, fmt.Errorf("no RPC URLs provided")
	}

	c := &Client{
		chainID:    chainID,
		rpcURLs:    rpcURLs,
		wsURLs:     wsURLs,
		currentIdx: 0,
		log:        log,
		timeout:    30 * time.Second,
		maxRetries: 3,
		backoff:    2 * time.Second,
	}

	// Connect to first available RPC
	if err := c.connect(); err != nil {
		return nil, errors.Wrap(err, "failed to connect to any RPC")
	}

	return c, nil
}

// connect establishes connection to an RPC endpoint
func (c *Client) connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Try each RPC URL
	for i := 0; i < len(c.rpcURLs); i++ {
		url := c.rpcURLs[c.currentIdx]

		ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
		client, err := ethclient.DialContext(ctx, url)
		cancel()

		if err != nil {
			c.log.Warn("Failed to connect to RPC",
				zap.String("url", url),
				zap.Error(err),
			)
			c.currentIdx = (c.currentIdx + 1) % len(c.rpcURLs)
			continue
		}

		// Test connection
		ctx, cancel = context.WithTimeout(context.Background(), c.timeout)
		_, err = client.ChainID(ctx)
		cancel()

		if err != nil {
			client.Close()
			c.log.Warn("RPC connection test failed",
				zap.String("url", url),
				zap.Error(err),
			)
			c.currentIdx = (c.currentIdx + 1) % len(c.rpcURLs)
			continue
		}

		// Connection successful
		if c.client != nil {
			c.client.Close()
		}
		c.client = client

		c.log.Info("Connected to RPC",
			zap.Int64("chain_id", c.chainID),
			zap.String("url", url),
		)

		return nil
	}

	return fmt.Errorf("failed to connect to any RPC endpoint")
}

// switchRPC switches to the next RPC endpoint
func (c *Client) switchRPC() error {
	c.mu.Lock()
	c.currentIdx = (c.currentIdx + 1) % len(c.rpcURLs)
	c.mu.Unlock()

	return c.connect()
}

// withRetry executes a function with retry logic
func (c *Client) withRetry(fn func() error) error {
	var lastErr error

	for attempt := 0; attempt < c.maxRetries; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}

		lastErr = err
		c.log.Warn("RPC call failed, retrying",
			zap.Int("attempt", attempt+1),
			zap.Int("max_retries", c.maxRetries),
			zap.Error(err),
		)

		// Try switching RPC on error
		if attempt < c.maxRetries-1 {
			if switchErr := c.switchRPC(); switchErr != nil {
				c.log.Error("Failed to switch RPC", zap.Error(switchErr))
			}
			time.Sleep(c.backoff)
		}
	}

	return errors.Wrap(lastErr, "max retries exceeded")
}

// Close closes the client connection
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.client != nil {
		c.client.Close()
		c.client = nil
	}
}

// ChainID returns the chain ID
func (c *Client) ChainID() int64 {
	return c.chainID
}

// GetLatestBlockNumber returns the latest block number
func (c *Client) GetLatestBlockNumber(ctx context.Context) (uint64, error) {
	var blockNumber uint64

	err := c.withRetry(func() error {
		c.mu.RLock()
		client := c.client
		c.mu.RUnlock()

		header, err := client.HeaderByNumber(ctx, nil)
		if err != nil {
			return err
		}

		blockNumber = header.Number.Uint64()
		return nil
	})

	return blockNumber, err
}

// GetBalance returns the balance of an address
func (c *Client) GetBalance(ctx context.Context, address common.Address, blockNumber *big.Int) (*big.Int, error) {
	var balance *big.Int

	err := c.withRetry(func() error {
		c.mu.RLock()
		client := c.client
		c.mu.RUnlock()

		bal, err := client.BalanceAt(ctx, address, blockNumber)
		if err != nil {
			return err
		}

		balance = bal
		return nil
	})

	return balance, err
}

// FilterLogs returns logs matching the query
func (c *Client) FilterLogs(ctx context.Context, query ethereum.FilterQuery) ([]types.Log, error) {
	var logs []types.Log

	err := c.withRetry(func() error {
		c.mu.RLock()
		client := c.client
		c.mu.RUnlock()

		result, err := client.FilterLogs(ctx, query)
		if err != nil {
			return err
		}

		logs = result
		return nil
	})

	return logs, err
}

// CallContract executes a contract call
func (c *Client) CallContract(ctx context.Context, msg ethereum.CallMsg, blockNumber *big.Int) ([]byte, error) {
	var result []byte

	err := c.withRetry(func() error {
		c.mu.RLock()
		client := c.client
		c.mu.RUnlock()

		data, err := client.CallContract(ctx, msg, blockNumber)
		if err != nil {
			return err
		}

		result = data
		return nil
	})

	return result, err
}

// GetBlockByNumber returns a block by number
func (c *Client) GetBlockByNumber(ctx context.Context, number *big.Int) (*types.Block, error) {
	var block *types.Block

	err := c.withRetry(func() error {
		c.mu.RLock()
		client := c.client
		c.mu.RUnlock()

		blk, err := client.BlockByNumber(ctx, number)
		if err != nil {
			return err
		}

		block = blk
		return nil
	})

	return block, err
}

// GetTransactionReceipt returns the receipt of a transaction
func (c *Client) GetTransactionReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error) {
	var receipt *types.Receipt

	err := c.withRetry(func() error {
		c.mu.RLock()
		client := c.client
		c.mu.RUnlock()

		rcpt, err := client.TransactionReceipt(ctx, txHash)
		if err != nil {
			return err
		}

		receipt = rcpt
		return nil
	})

	return receipt, err
}

// Client returns the underlying ethclient (use with caution)
func (c *Client) Client() *ethclient.Client {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.client
}
