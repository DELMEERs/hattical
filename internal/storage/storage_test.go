package storage

import (
	"context"
	"database/sql"
	"errors"
	"github.com/DELMEERs/hattical/internal/demo"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestSnapshotsAndCache(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	v, e := demo.Snapshot()
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Save(ctx, v); e != nil {
		t.Fatal(e)
	}
	if e = s.Save(ctx, v); e == nil {
		t.Fatal("duplicate accepted")
	}
	got, e := s.Load(ctx, "")
	if e != nil || got.ID != v.ID {
		t.Fatal(got, e)
	}
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := s.Load(ctx, v.ID); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	list, e := s.List(ctx, 0, 10)
	if e != nil || len(list) != 1 {
		t.Fatal(list, e)
	}
	if _, e = s.List(ctx, -1, 10); e == nil {
		t.Fatal("bounds")
	}
	if e = s.PutCache(ctx, "x", []byte("[]"), v.StartedAt); e != nil {
		t.Fatal(e)
	}
	b, at, e := s.GetCache(ctx, "x")
	if e != nil || string(b) != "[]" || !at.Equal(v.StartedAt) {
		t.Fatal(string(b), at, e)
	}
	if e = s.Delete(ctx, v.ID); e != nil {
		t.Fatal(e)
	}
	if e = s.Delete(ctx, v.ID); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal(e)
	}
	st, e := os.Stat(path)
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal(st, e)
	}
}
func TestCorruptIncompatibleAndPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.db")
	if e := os.WriteFile(path, []byte("garbage"), 0600); e != nil {
		t.Fatal(e)
	}
	if s, e := Open(path); e == nil {
		s.Close()
		t.Fatal("corruption accepted")
	}
	path = filepath.Join(dir, "future.db")
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("PRAGMA user_version=99"); e != nil {
		t.Fatal(e)
	}
	s.Close()
	if s, e := Open(path); e == nil {
		s.Close()
		t.Fatal("future version accepted")
	}
	path = filepath.Join(dir, "public.db")
	if e := os.WriteFile(path, nil, 0644); e != nil {
		t.Fatal(e)
	}
	if s, e := Open(path); e == nil {
		s.Close()
		t.Fatal("public database accepted")
	}
}
