package brain

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/alash3al/stash/internal/db"
	"github.com/alash3al/stash/internal/embedder"
	"github.com/alash3al/stash/internal/queries"
)

func TestApplyDedupeManifestDryRunPreservesTotals(t *testing.T) {
	dsn := os.Getenv("STASH_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("STASH_TEST_POSTGRES_DSN is not set")
	}
	ctx := context.Background()
	const dim = 3
	pool, err := db.Open(ctx, dsn, "test-embedding", dim)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	q, _ := queries.New()
	b, err := New(pool, &embedder.Fake{Dimensions: dim}, stubReasoner{}, q, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	_, mpath, _, _ := runtime.Caller(0)
	manifest := filepath.Join(filepath.Dir(mpath), "..", "..", "data", "namespace-dedupe-shop102.json")
	m, err := LoadDedupeManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	report, err := b.ApplyDedupeManifest(ctx, m, true)
	if err != nil {
		t.Fatal(err)
	}
	if report.Before.Total() != report.After.Total() {
		t.Fatalf("dry-run totals differ: before=%d after=%d", report.Before.Total(), report.After.Total())
	}
	if len(report.SkippedMerges) != len(m.Merges) {
		t.Fatalf("expected %d planned merges, got %d", len(m.Merges), len(report.SkippedMerges))
	}
}
