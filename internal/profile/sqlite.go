package profile

import (
	"database/sql"
	"errors"
	"time"
)

type SQLiteStore struct {
	db *sql.DB
}

func NewSQLiteStore(db *sql.DB) (*SQLiteStore, error) {
	if db == nil {
		return nil, errors.New("profile database is required")
	}
	if _, err := db.Exec("PRAGMA secure_delete = ON"); err != nil {
		return nil, err
	}
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS candidate_profile (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			resume_text TEXT NOT NULL DEFAULT '',
			vacancy_text TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL
		)
	`); err != nil {
		return nil, err
	}
	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) Get() (Profile, error) {
	var result Profile
	err := s.db.QueryRow(`
		SELECT resume_text, vacancy_text, updated_at
		FROM candidate_profile WHERE id = 1
	`).Scan(&result.ResumeText, &result.VacancyText, &result.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Profile{}, nil
	}
	if err != nil {
		return Profile{}, err
	}
	return result, nil
}

func (s *SQLiteStore) Save(candidate Profile) error {
	if err := candidate.Validate(); err != nil {
		return err
	}
	_, err := s.db.Exec(`
		INSERT INTO candidate_profile (id, resume_text, vacancy_text, updated_at)
		VALUES (1, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			resume_text = excluded.resume_text,
			vacancy_text = excluded.vacancy_text,
			updated_at = excluded.updated_at
	`, candidate.ResumeText, candidate.VacancyText, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

func (s *SQLiteStore) Clear() error {
	// Secure-delete overwrites deleted cell content before VACUUM compacts
	// the local database. The database pool is restricted to one connection.
	if _, err := s.db.Exec("PRAGMA secure_delete = ON"); err != nil {
		return err
	}
	if _, err := s.db.Exec("DELETE FROM candidate_profile WHERE id = 1"); err != nil {
		return err
	}
	_, err := s.db.Exec("VACUUM")
	return err
}
