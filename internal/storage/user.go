package storage

import (
	"database/sql"

	"github.com/c0mm4nd/telealert/internal/models"
	"github.com/pkg/errors"
)

// CreateUser creates a new user
func (db *DB) CreateUser(user *models.User) error {
	query := `
		INSERT INTO users (telegram_id, username, first_name, last_name, language_code, is_active)
		VALUES (?, ?, ?, ?, ?, ?)
	`

	result, err := db.conn.Exec(query,
		user.TelegramID,
		user.Username,
		user.FirstName,
		user.LastName,
		user.LanguageCode,
		user.IsActive,
	)
	if err != nil {
		return errors.Wrap(err, "failed to create user")
	}

	id, err := result.LastInsertId()
	if err != nil {
		return errors.Wrap(err, "failed to get last insert id")
	}

	user.ID = id
	return nil
}

// GetUserByTelegramID retrieves a user by Telegram ID
func (db *DB) GetUserByTelegramID(telegramID int64) (*models.User, error) {
	query := `
		SELECT id, telegram_id, username, first_name, last_name, language_code, is_active, created_at, updated_at
		FROM users
		WHERE telegram_id = ?
	`

	var user models.User
	err := db.conn.QueryRow(query, telegramID).Scan(
		&user.ID,
		&user.TelegramID,
		&user.Username,
		&user.FirstName,
		&user.LastName,
		&user.LanguageCode,
		&user.IsActive,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, errors.Wrap(err, "failed to get user")
	}

	return &user, nil
}

// GetUserByID retrieves a user by ID
func (db *DB) GetUserByID(id int64) (*models.User, error) {
	query := `
		SELECT id, telegram_id, username, first_name, last_name, language_code, is_active, created_at, updated_at
		FROM users
		WHERE id = ?
	`

	var user models.User
	err := db.conn.QueryRow(query, id).Scan(
		&user.ID,
		&user.TelegramID,
		&user.Username,
		&user.FirstName,
		&user.LastName,
		&user.LanguageCode,
		&user.IsActive,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, errors.Wrap(err, "failed to get user")
	}

	return &user, nil
}

// UpdateUser updates an existing user
func (db *DB) UpdateUser(user *models.User) error {
	query := `
		UPDATE users
		SET username = ?, first_name = ?, last_name = ?, language_code = ?, is_active = ?
		WHERE id = ?
	`

	_, err := db.conn.Exec(query,
		user.Username,
		user.FirstName,
		user.LastName,
		user.LanguageCode,
		user.IsActive,
		user.ID,
	)

	return errors.Wrap(err, "failed to update user")
}

// GetOrCreateUser gets a user by Telegram ID or creates if not exists
func (db *DB) GetOrCreateUser(telegramID int64, username, firstName, lastName, languageCode string) (*models.User, error) {
	user, err := db.GetUserByTelegramID(telegramID)
	if err != nil {
		return nil, err
	}

	if user != nil {
		// Update user info if changed
		if user.Username != username || user.FirstName != firstName || user.LastName != lastName {
			user.Username = username
			user.FirstName = firstName
			user.LastName = lastName
			if err := db.UpdateUser(user); err != nil {
				return nil, err
			}
		}
		return user, nil
	}

	// Create new user
	newUser := &models.User{
		TelegramID:   telegramID,
		Username:     username,
		FirstName:    firstName,
		LastName:     lastName,
		LanguageCode: languageCode,
		IsActive:     true,
	}

	if err := db.CreateUser(newUser); err != nil {
		return nil, err
	}

	return newUser, nil
}
