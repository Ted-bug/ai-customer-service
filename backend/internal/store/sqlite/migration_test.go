package sqlite

import (
	"context"
	"path/filepath"
	"testing"
)

func TestMigrationsAreRecordedAndIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "migrate.db")
	store, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("首次打开失败: %v", err)
	}
	var count int
	if err := store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil {
		t.Fatalf("查询迁移记录失败: %v", err)
	}
	if count == 0 {
		t.Fatal("至少应记录一条基线迁移")
	}
	_ = store.Close()

	store2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("重复打开失败: %v", err)
	}
	defer store2.Close()
	var count2 int
	if err := store2.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&count2); err != nil {
		t.Fatalf("查询迁移记录失败: %v", err)
	}
	if count2 != count {
		t.Fatalf("重复启动不应重复执行迁移: before=%d after=%d", count, count2)
	}
}
