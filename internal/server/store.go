package server

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"errors"

	_ "modernc.org/sqlite"

	"monke/internal/sim"
	"monke/internal/world"
)

// Store guarda la partida en un archivo SQLite.
type Store struct{ db *sql.DB }

func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS world (id INTEGER PRIMARY KEY CHECK (id = 1), data BLOB NOT NULL);
		CREATE TABLE IF NOT EXISTS players (name TEXT PRIMARY KEY, data TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, data TEXT NOT NULL);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

// Backup copia la partida a un archivo nuevo.
func (s *Store) Backup(path string) error {
	_, err := s.db.Exec(`VACUUM INTO ?`, path)
	return err
}

func (s *Store) Close() error { return s.db.Close() }

// Load devuelve un mundo nil si la partida es nueva.
func (s *Store) Load() (*world.World, map[string]sim.Player, error) {
	players := map[string]sim.Player{}
	var blob []byte
	err := s.db.QueryRow(`SELECT data FROM world WHERE id = 1`).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, players, nil
	}
	if err != nil {
		return nil, nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(blob))
	if err != nil {
		return nil, nil, err
	}
	var d world.Dump
	if err := json.NewDecoder(zr).Decode(&d); err != nil {
		return nil, nil, err
	}
	w, err := world.FromDump(d)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.db.Query(`SELECT name, data FROM players`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name, data string
		var p sim.Player
		if err := rows.Scan(&name, &data); err != nil {
			return nil, nil, err
		}
		if err := json.Unmarshal([]byte(data), &p); err != nil {
			return nil, nil, err
		}
		players[name] = p
	}
	return w, players, rows.Err()
}

// Difficulty es la normal en partidas nuevas o de antes de que se pudiera elegir.
func (s *Store) Difficulty() (d sim.Difficulty, err error) {
	var data string
	err = s.db.QueryRow(`SELECT data FROM settings WHERE key = 'difficulty'`).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return d, nil
	}
	if err != nil {
		return d, err
	}
	return d, json.Unmarshal([]byte(data), &d)
}

// Save lo escribe todo en una transacción: o se guarda entero o no cambia nada.
func (s *Store) Save(d world.Dump, players map[string]sim.Player, diff sim.Difficulty) error {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := json.NewEncoder(zw).Encode(d); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT OR REPLACE INTO world (id, data) VALUES (1, ?)`, buf.Bytes()); err != nil {
		return err
	}
	data, err := json.Marshal(diff)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO settings (key, data) VALUES ('difficulty', ?)`, string(data)); err != nil {
		return err
	}
	for name, p := range players {
		data, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO players (name, data) VALUES (?, ?)`, name, string(data)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
