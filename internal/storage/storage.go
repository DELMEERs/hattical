// Package storage provides atomic SQLite snapshots and a persistent OSV cache.
package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/DELMEERs/hattical/internal/snapshot"
	"github.com/DELMEERs/hattical/migrations"
	_ "modernc.org/sqlite"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Store struct{ db *sql.DB }

func DefaultPath() (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	if !filepath.IsAbs(base) {
		return "", fmt.Errorf("XDG_DATA_HOME must be absolute")
	}
	return filepath.Join(base, "hattical", "hattical.db"), nil
}
func Open(path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
		return nil, err
	}
	if st, e := os.Lstat(abs); e == nil {
		if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
			return nil, fmt.Errorf("database must be a regular private file (0600)")
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	f, err := os.OpenFile(abs, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: abs}
	db, err := sql.Open("sqlite", u.String()+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db}
	fail := func(err error) (*Store, error) { db.Close(); return nil, err }
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return fail(err)
	}
	if version > 1 {
		return fail(fmt.Errorf("unsupported storage schema %d", version))
	}
	tx, err := db.Begin()
	if err != nil {
		return fail(err)
	}
	if _, err = tx.Exec(migrations.Initial); err != nil {
		tx.Rollback()
		return fail(err)
	}
	if err = tx.Commit(); err != nil {
		return fail(err)
	}
	var integrity string
	if err = db.QueryRow("PRAGMA quick_check").Scan(&integrity); err != nil {
		return fail(err)
	}
	if integrity != "ok" {
		return fail(fmt.Errorf("database integrity: %s", integrity))
	}
	return s, nil
}
func (s *Store) Close() error { return s.db.Close() }
func (s *Store) Save(ctx context.Context, v snapshot.Snapshot) error {
	if err := v.Validate(); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(b) > snapshot.MaxImportBytes {
		return fmt.Errorf("snapshot exceeds storage limit")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, "INSERT INTO snapshots(id,started_at,payload) VALUES(?,?,?)", v.ID, v.StartedAt.Format(time.RFC3339Nano), b)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) Load(ctx context.Context, id string) (snapshot.Snapshot, error) {
	var b []byte
	var err error
	if id == "" {
		err = s.db.QueryRowContext(ctx, "SELECT payload FROM snapshots ORDER BY started_at DESC,id LIMIT 1").Scan(&b)
	} else {
		err = s.db.QueryRowContext(ctx, "SELECT payload FROM snapshots WHERE id=?", id).Scan(&b)
	}
	if err != nil {
		return snapshot.Snapshot{}, err
	}
	return snapshot.Decode(strings.NewReader(string(b)))
}

type Summary struct {
	ID        string `json:"id"`
	StartedAt string `json:"started_at"`
}

func (s *Store) List(ctx context.Context, offset, limit int) ([]Summary, error) {
	if offset < 0 || limit < 1 || limit > 1000 {
		return nil, fmt.Errorf("invalid pagination")
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,started_at FROM snapshots ORDER BY started_at DESC,id LIMIT ? OFFSET ?", limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Summary{}
	for rows.Next() {
		var v Summary
		if err = rows.Scan(&v.ID, &v.StartedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) Delete(ctx context.Context, id string) error {
	r, err := s.db.ExecContext(ctx, "DELETE FROM snapshots WHERE id=?", id)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
func (s *Store) GetCache(ctx context.Context, key string) ([]byte, time.Time, error) {
	var b []byte
	var at string
	err := s.db.QueryRowContext(ctx, "SELECT payload,checked_at FROM osv_cache WHERE cache_key=?", key).Scan(&b, &at)
	if err != nil {
		return nil, time.Time{}, err
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	return b, t, err
}
func (s *Store) PutCache(ctx context.Context, key string, b []byte, at time.Time) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO osv_cache(cache_key,checked_at,payload) VALUES(?,?,?) ON CONFLICT(cache_key) DO UPDATE SET checked_at=excluded.checked_at,payload=excluded.payload", key, at.Format(time.RFC3339Nano), b)
	return err
}
