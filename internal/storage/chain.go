package storage

import (
	"database/sql"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/pkg/errors"
)

// UpsertChain inserts or updates a chain configuration
func (db *DB) UpsertChain(chain *models.Chain) error {
	rpcURLsJSON, err := chain.RPCURLsJSON()
	if err != nil {
		return errors.Wrap(err, "failed to marshal rpc urls")
	}

	wsURLsJSON, err := chain.WSURLsJSON()
	if err != nil {
		return errors.Wrap(err, "failed to marshal ws urls")
	}

	query := `
		INSERT INTO chains (chain_id, name, symbol, rpc_urls, ws_urls, explorer_url, decimals, is_active)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(chain_id) DO UPDATE SET
			name = excluded.name,
			symbol = excluded.symbol,
			rpc_urls = excluded.rpc_urls,
			ws_urls = excluded.ws_urls,
			explorer_url = excluded.explorer_url,
			decimals = excluded.decimals,
			is_active = excluded.is_active
	`

	result, err := db.conn.Exec(query,
		chain.ChainID,
		chain.Name,
		chain.Symbol,
		rpcURLsJSON,
		wsURLsJSON,
		chain.ExplorerURL,
		chain.Decimals,
		chain.IsActive,
	)

	if err != nil {
		return errors.Wrap(err, "failed to upsert chain")
	}

	if chain.ID == 0 {
		id, err := result.LastInsertId()
		if err == nil {
			chain.ID = id
		}
	}

	return nil
}

// GetChainByChainID retrieves a chain by chain ID
func (db *DB) GetChainByChainID(chainID int64) (*models.Chain, error) {
	query := `
		SELECT id, chain_id, name, symbol, rpc_urls, ws_urls, explorer_url, decimals, is_active, created_at
		FROM chains
		WHERE chain_id = ?
	`

	var chain models.Chain
	var rpcURLsJSON, wsURLsJSON sql.NullString

	err := db.conn.QueryRow(query, chainID).Scan(
		&chain.ID,
		&chain.ChainID,
		&chain.Name,
		&chain.Symbol,
		&rpcURLsJSON,
		&wsURLsJSON,
		&chain.ExplorerURL,
		&chain.Decimals,
		&chain.IsActive,
		&chain.CreatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, errors.Wrap(err, "failed to get chain")
	}

	if rpcURLsJSON.Valid {
		_ = chain.LoadRPCURLsFromJSON(rpcURLsJSON.String)
	}
	if wsURLsJSON.Valid {
		_ = chain.LoadWSURLsFromJSON(wsURLsJSON.String)
	}

	return &chain, nil
}

// GetAllActiveChains retrieves all active chains
func (db *DB) GetAllActiveChains() ([]*models.Chain, error) {
	query := `
		SELECT id, chain_id, name, symbol, rpc_urls, ws_urls, explorer_url, decimals, is_active, created_at
		FROM chains
		WHERE is_active = 1
		ORDER BY chain_id ASC
	`

	rows, err := db.conn.Query(query)
	if err != nil {
		return nil, errors.Wrap(err, "failed to query active chains")
	}
	defer rows.Close()

	var chains []*models.Chain
	for rows.Next() {
		var chain models.Chain
		var rpcURLsJSON, wsURLsJSON sql.NullString

		err := rows.Scan(
			&chain.ID,
			&chain.ChainID,
			&chain.Name,
			&chain.Symbol,
			&rpcURLsJSON,
			&wsURLsJSON,
			&chain.ExplorerURL,
			&chain.Decimals,
			&chain.IsActive,
			&chain.CreatedAt,
		)

		if err != nil {
			return nil, errors.Wrap(err, "failed to scan chain")
		}

		if rpcURLsJSON.Valid {
			_ = chain.LoadRPCURLsFromJSON(rpcURLsJSON.String)
		}
		if wsURLsJSON.Valid {
			_ = chain.LoadWSURLsFromJSON(wsURLsJSON.String)
		}

		chains = append(chains, &chain)
	}

	return chains, nil
}
