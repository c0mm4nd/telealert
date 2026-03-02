package chain

import (
	"context"
	"fmt"
	"sync"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/pkg/errors"
	"go.uber.org/zap"
)

// Manager manages multiple blockchain clients
type Manager struct {
	clients map[int64]*Client // chainID -> Client
	chains  map[int64]*models.Chain
	mu      sync.RWMutex
	log     *zap.Logger
}

// NewManager creates a new chain manager
func NewManager(chains []*models.Chain, log *zap.Logger) (*Manager, error) {
	m := &Manager{
		clients: make(map[int64]*Client),
		chains:  make(map[int64]*models.Chain),
		log:     log,
	}

	// Initialize clients for each chain
	for _, chain := range chains {
		if !chain.IsActive {
			continue
		}

		client, err := NewClient(chain.ChainID, chain.RPCURLs, chain.WSURLs, log)
		if err != nil {
			log.Warn("Failed to initialize client for chain",
				zap.String("chain", chain.Name),
				zap.Int64("chain_id", chain.ChainID),
				zap.Error(err),
			)
			continue
		}

		m.clients[chain.ChainID] = client
		m.chains[chain.ChainID] = chain

		log.Info("Chain client initialized",
			zap.String("chain", chain.Name),
			zap.Int64("chain_id", chain.ChainID),
		)
	}

	if len(m.clients) == 0 {
		return nil, fmt.Errorf("no chain clients initialized")
	}

	return m, nil
}

// GetClient returns a client for the specified chain
func (m *Manager) GetClient(chainID int64) (*Client, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	client, exists := m.clients[chainID]
	if !exists {
		return nil, fmt.Errorf("no client for chain ID %d", chainID)
	}

	return client, nil
}

// GetChain returns chain information
func (m *Manager) GetChain(chainID int64) (*models.Chain, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	chain, exists := m.chains[chainID]
	if !exists {
		return nil, fmt.Errorf("chain ID %d not found", chainID)
	}

	return chain, nil
}

// GetAllChains returns all active chains
func (m *Manager) GetAllChains() []*models.Chain {
	m.mu.RLock()
	defer m.mu.RUnlock()

	chains := make([]*models.Chain, 0, len(m.chains))
	for _, chain := range m.chains {
		chains = append(chains, chain)
	}

	return chains
}

// AddChain adds a new chain client
func (m *Manager) AddChain(chain *models.Chain) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.clients[chain.ChainID]; exists {
		return fmt.Errorf("chain %d already exists", chain.ChainID)
	}

	client, err := NewClient(chain.ChainID, chain.RPCURLs, chain.WSURLs, m.log)
	if err != nil {
		return errors.Wrap(err, "failed to create client")
	}

	m.clients[chain.ChainID] = client
	m.chains[chain.ChainID] = chain

	m.log.Info("Chain added",
		zap.String("chain", chain.Name),
		zap.Int64("chain_id", chain.ChainID),
	)

	return nil
}

// RemoveChain removes a chain client
func (m *Manager) RemoveChain(chainID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	client, exists := m.clients[chainID]
	if !exists {
		return fmt.Errorf("chain %d not found", chainID)
	}

	client.Close()
	delete(m.clients, chainID)
	delete(m.chains, chainID)

	m.log.Info("Chain removed", zap.Int64("chain_id", chainID))

	return nil
}

// HealthCheck checks the health of all chain clients
func (m *Manager) HealthCheck(ctx context.Context) map[int64]error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	results := make(map[int64]error)

	for chainID, client := range m.clients {
		_, err := client.GetLatestBlockNumber(ctx)
		results[chainID] = err

		if err != nil {
			m.log.Warn("Chain health check failed",
				zap.Int64("chain_id", chainID),
				zap.Error(err),
			)
		}
	}

	return results
}

// Close closes all clients
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, client := range m.clients {
		client.Close()
	}

	m.clients = make(map[int64]*Client)
	m.chains = make(map[int64]*models.Chain)

	m.log.Info("All chain clients closed")
}
