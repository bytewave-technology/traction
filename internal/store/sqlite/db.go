package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/traction-analytics/traction/internal/store"
)

func init() {
	store.Register("standalone", Open)
}

type SQLiteStore struct {
	db *sql.DB
	// explorerDB serves the SQL explorer: read-only, and a connection is
	// closed after each query instead of going back to the pool.
	explorerDB *sql.DB
	dbPath     string
	replayDir  string
}

func Open(dbPath, replayDir string) (*store.Bundle, error) {
	isMemory := dbPath == ":memory:" || strings.HasPrefix(dbPath, "file::memory:")
	if !isMemory {
		if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create db dir: %w", err)
			}
		}
	}
	if replayDir != "" {
		if err := os.MkdirAll(replayDir, 0o755); err != nil {
			return nil, fmt.Errorf("create replay dir: %w", err)
		}
	}

	dsn := buildDSN(dbPath, isMemory)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	if isMemory {
		db.SetMaxOpenConns(1)
	} else {
		// WAL allows concurrent readers and serialized writers; keeping a bounded pool prevents busy thrashing.
		db.SetMaxOpenConns(4)
		db.SetMaxIdleConns(4)
	}

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA synchronous=NORMAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA cache_size=-64000;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec %s: %w", p, err)
		}
	}

	s := &SQLiteStore{
		db:        db,
		dbPath:    dbPath,
		replayDir: replayDir,
	}

	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sqlite: %w", err)
	}

	if !isMemory {
		roDSN := dbPath + "?mode=ro&_pragma=busy_timeout(3000)"
		if strings.Contains(dbPath, "?") {
			roDSN = dbPath + "&mode=ro&_pragma=busy_timeout(3000)"
		}
		ro, err := sql.Open("sqlite", roDSN)
		if err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("open sqlite explorer: %w", err)
		}
		ro.SetMaxOpenConns(2)
		ro.SetMaxIdleConns(0)
		s.explorerDB = ro
	}

	return &store.Bundle{
		Meta:          s,
		Events:        s,
		Replays:       s,
		Identity:      s,
		Flags:         s,
		Experiments:   s,
		Analytics:     s,
		Observability: s,
		Access:        s,
		Ping: func(ctx context.Context) error {
			return db.PingContext(ctx)
		},
		Close: func() error {
			if s.explorerDB != nil {
				_ = s.explorerDB.Close()
			}
			return db.Close()
		},
	}, nil
}

func buildDSN(dbPath string, isMemory bool) string {
	sep := "?"
	if strings.Contains(dbPath, "?") {
		sep = "&"
	}
	params := []string{
		"_pragma=foreign_keys(ON)",
		"_pragma=busy_timeout(5000)",
		"_pragma=synchronous(NORMAL)",
		"_pragma=cache_size(-64000)",
	}
	if !isMemory {
		params = append([]string{"_pragma=journal_mode(WAL)"}, params...)
	}
	return dbPath + sep + strings.Join(params, "&")
}

func isUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "constraint failed: UNIQUE")
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
