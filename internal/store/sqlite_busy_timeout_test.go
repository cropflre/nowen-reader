package store

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

func TestSQLiteBusyTimeoutAppliesToEveryPooledConnection(t *testing.T) {
	setupTestDB(t)

	ctx := context.Background()
	const poolSize = 8
	conns := make([]*sql.Conn, 0, poolSize)
	t.Cleanup(func() {
		for _, conn := range conns {
			_ = conn.Close()
		}
	})

	for i := 0; i < poolSize; i++ {
		conn, err := DB().Conn(ctx)
		if err != nil {
			t.Fatalf("open pooled connection %d: %v", i, err)
		}
		conns = append(conns, conn)

		var foreignKeys int
		if err := conn.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
			t.Fatalf("read foreign_keys on connection %d: %v", i, err)
		}
		if foreignKeys != 1 {
			t.Fatalf("connection %d foreign_keys=%d, want 1", i, foreignKeys)
		}

		var timeout int
		if err := conn.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&timeout); err != nil {
			t.Fatalf("read busy_timeout on connection %d: %v", i, err)
		}
		if timeout != 30000 {
			t.Fatalf("connection %d busy_timeout=%d, want 30000", i, timeout)
		}

		var synchronous int
		if err := conn.QueryRowContext(ctx, `PRAGMA synchronous`).Scan(&synchronous); err != nil {
			t.Fatalf("read synchronous on connection %d: %v", i, err)
		}
		if synchronous != 1 { // NORMAL
			t.Fatalf("connection %d synchronous=%d, want 1 (NORMAL)", i, synchronous)
		}

		var cacheSize int
		if err := conn.QueryRowContext(ctx, `PRAGMA cache_size`).Scan(&cacheSize); err != nil {
			t.Fatalf("read cache_size on connection %d: %v", i, err)
		}
		if cacheSize != -32000 {
			t.Fatalf("connection %d cache_size=%d, want -32000", i, cacheSize)
		}

		var mmapSize int64
		if err := conn.QueryRowContext(ctx, `PRAGMA mmap_size`).Scan(&mmapSize); err != nil {
			t.Fatalf("read mmap_size on connection %d: %v", i, err)
		}
		if mmapSize != 268435456 {
			t.Fatalf("connection %d mmap_size=%d, want 268435456", i, mmapSize)
		}

		var tempStore int
		if err := conn.QueryRowContext(ctx, `PRAGMA temp_store`).Scan(&tempStore); err != nil {
			t.Fatalf("read temp_store on connection %d: %v", i, err)
		}
		if tempStore != 2 { // MEMORY
			t.Fatalf("connection %d temp_store=%d, want 2 (MEMORY)", i, tempStore)
		}

		var journalMode string
		if err := conn.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journalMode); err != nil {
			t.Fatalf("read journal_mode on connection %d: %v", i, err)
		}
		if strings.ToLower(journalMode) != "wal" {
			t.Fatalf("connection %d journal_mode=%q, want wal", i, journalMode)
		}
	}
}

func TestAutoRepairIndexesQuickCheckHealthyDB(t *testing.T) {
	setupTestDB(t)

	if err := autoRepairIndexes(); err != nil {
		t.Fatalf("autoRepairIndexes() on healthy DB returned error: %v", err)
	}
}
