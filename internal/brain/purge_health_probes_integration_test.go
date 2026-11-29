package brain

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alash3al/stash/internal/db"
	"github.com/alash3al/stash/internal/queries"
	"github.com/pgvector/pgvector-go"
)

// TestForgetExactContentHealthProbe documents SHOP-104: forgetting by the exact
// canary string must remove that episode even when similar probes share a namespace.
func TestForgetExactContentHealthProbe(t *testing.T) {
	dsn := os.Getenv("STASH_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("STASH_TEST_POSTGRES_DSN is not set")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, dsn, "test-embedding", 3)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	q, err := queries.New()
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(pool, episodeOnlyTestEmbedder{}, &countingReasoner{}, q, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	stamp := time.Now().UnixNano()
	slug := fmt.Sprintf("%s/shop-104-%d", HealthProbeNamespacePrefix, stamp)
	nsID := createTestNamespace(t, b, ctx, slug)

	insertEpisode := func(content string) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx,
			`INSERT INTO episodes (namespace_id, content, embedding, embedding_model, occurred_at)
			 VALUES ($1, $2, $3, 'test-embedding', now()) RETURNING id`,
			nsID, content, pgvector.NewVector([]float32{1, 0, 0}),
		).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	older := "MotionOS memory spine canary mc-canary-old. Ephemeral health probe — safe to forget."
	target := fmt.Sprintf("MotionOS memory spine canary mc-canary-%d. Ephemeral health probe — safe to forget.", stamp)
	olderID := insertEpisode(older)
	targetID := insertEpisode(target)

	got, err := b.Forget(ctx, []string{slug}, ForgetInput{About: target})
	if err != nil {
		t.Fatal(err)
	}
	if got.EpisodesAffected != 1 {
		t.Fatalf("forget = %+v, want 1 episode affected", got)
	}

	var targetDeleted bool
	if err := pool.QueryRow(ctx, "SELECT deleted_at IS NOT NULL FROM episodes WHERE id = $1", targetID).Scan(&targetDeleted); err != nil || !targetDeleted {
		t.Fatalf("target episode %d should be deleted", targetID)
	}
	var olderDeleted bool
	if err := pool.QueryRow(ctx, "SELECT deleted_at IS NOT NULL FROM episodes WHERE id = $1", olderID).Scan(&olderDeleted); err != nil || olderDeleted {
		t.Fatalf("older probe episode %d must remain", olderID)
	}
}

func TestPurgeHealthProbesIntegration(t *testing.T) {
	b, ctx := openEpisodeOnlyTestBrain(t, DefaultConfig())
	stamp := time.Now().UnixNano()
	slug := fmt.Sprintf("%s/purge-%d", HealthProbeNamespacePrefix, stamp)
	childSlug := slug + "/child"
	otherSlug := fmt.Sprintf("%s/other-%d", HealthProbeNamespacePrefix, stamp)
	nsID := createTestNamespace(t, b, ctx, slug)
	childNSID := createTestNamespace(t, b, ctx, childSlug)
	otherNSID := createTestNamespace(t, b, ctx, otherSlug)

	insertEpisode := func(targetNSID int64, content string) {
		t.Helper()
		if _, err := b.pool.Exec(ctx,
			`INSERT INTO episodes (namespace_id, content, embedding, embedding_model, occurred_at)
			 VALUES ($1, $2, $3, 'test-embedding', now())`,
			targetNSID, content, pgvector.NewVector([]float32{1, 0, 0}),
		); err != nil {
			t.Fatal(err)
		}
	}
	insertFact := func(targetNSID int64, content string) {
		t.Helper()
		if _, err := b.pool.Exec(ctx,
			`INSERT INTO facts (namespace_id, content, embedding, embedding_model, confidence, valid_from)
			 VALUES ($1, $2, $3, 'test-embedding', 0.9, now())`,
			targetNSID, content, pgvector.NewVector([]float32{1, 0, 0}),
		); err != nil {
			t.Fatal(err)
		}
	}

	probe := "MotionOS memory spine canary mc-canary-purge. Ephemeral health probe — safe to forget."
	childProbe := "2026-09-04 Stash health probe: steward write round-trip. Safe to forget."
	insertEpisode(nsID, probe)
	insertFact(nsID, probe)
	insertEpisode(nsID, "permanent product note")
	insertEpisode(childNSID, childProbe)
	insertFact(childNSID, childProbe)
	insertEpisode(otherNSID, probe)

	dry, err := b.PurgeHealthProbes(ctx, slug, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if dry.Matched != 4 {
		t.Fatalf("dry run matched = %d, want 4 (2 in root + 2 in child descendant)", dry.Matched)
	}

	backup := filepath.Join(t.TempDir(), "health-probes-backup.json")
	applied, err := b.PurgeHealthProbes(ctx, slug, backup, false)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Matched != 4 || applied.Forgotten < 4 {
		t.Fatalf("apply = %+v, want matched=4 forgotten>=4", applied)
	}

	raw, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	var rows []HealthProbeBackupRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("backup rows = %d, want 4", len(rows))
	}
	seenSlugs := map[string]bool{}
	for _, r := range rows {
		seenSlugs[r.NamespaceSlug] = true
	}
	if !seenSlugs[slug] || !seenSlugs[childSlug] {
		t.Fatalf("expected backup rows from both %s and descendant %s, got %v", slug, childSlug, seenSlugs)
	}

	var remaining int
	if err := b.pool.QueryRow(ctx,
		`SELECT count(*) FROM episodes WHERE namespace_id = $1 AND deleted_at IS NULL`,
		nsID,
	).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 1 {
		t.Fatalf("active episodes after purge = %d, want 1 (non-probe left)", remaining)
	}

	var childRemaining int
	if err := b.pool.QueryRow(ctx,
		`SELECT count(*) FROM episodes WHERE namespace_id = $1 AND deleted_at IS NULL`,
		childNSID,
	).Scan(&childRemaining); err != nil {
		t.Fatal(err)
	}
	if childRemaining != 0 {
		t.Fatalf("active child episodes after purge = %d, want 0", childRemaining)
	}

	var otherRemaining int
	if err := b.pool.QueryRow(ctx,
		`SELECT count(*) FROM episodes WHERE namespace_id = $1 AND deleted_at IS NULL`,
		otherNSID,
	).Scan(&otherRemaining); err != nil {
		t.Fatal(err)
	}
	if otherRemaining != 1 {
		t.Fatalf("sibling namespace episode must remain untouched, got %d", otherRemaining)
	}

	again, err := b.PurgeHealthProbes(ctx, slug, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if again.Matched != 0 {
		t.Fatalf("probe count after purge = %d, want 0", again.Matched)
	}
}

func TestPurgeHealthProbesFactDerivedFromProbeEpisode(t *testing.T) {
	b, ctx := openEpisodeOnlyTestBrain(t, DefaultConfig())
	slug := fmt.Sprintf("%s/purge-derived-%d", HealthProbeNamespacePrefix, time.Now().UnixNano())
	nsID := createTestNamespace(t, b, ctx, slug)
	probe := "MotionOS memory spine canary mc-canary-derived. Ephemeral health probe — safe to forget."
	vec := pgvector.NewVector([]float32{1, 0, 0})

	var epID, factID int64
	if err := b.pool.QueryRow(ctx,
		`INSERT INTO episodes (namespace_id, content, embedding, embedding_model, occurred_at)
		 VALUES ($1, $2, $3, 'test-embedding', now()) RETURNING id`, nsID, probe, vec).Scan(&epID); err != nil {
		t.Fatal(err)
	}
	if err := b.pool.QueryRow(ctx,
		`INSERT INTO facts (namespace_id, content, embedding, embedding_model, confidence, valid_from)
		 VALUES ($1, $2, $3, 'test-embedding', 0.9, now()) RETURNING id`, nsID, probe, vec).Scan(&factID); err != nil {
		t.Fatal(err)
	}
	if _, err := b.pool.Exec(ctx, `INSERT INTO fact_sources (fact_id, episode_id) VALUES ($1, $2)`, factID, epID); err != nil {
		t.Fatal(err)
	}

	backup := filepath.Join(t.TempDir(), "backup.json")
	res, err := b.PurgeHealthProbes(ctx, slug, backup, false)
	if err != nil {
		t.Fatalf("purge must tolerate cascade-removed facts: %v", err)
	}
	if res.Matched != 2 {
		t.Fatalf("matched = %d, want 2", res.Matched)
	}
	var left int
	if err := b.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM facts WHERE id=$1 AND deleted_at IS NULL)+(SELECT count(*) FROM episodes WHERE id=$2 AND deleted_at IS NULL)`, factID, epID).Scan(&left); err != nil || left != 0 {
		t.Fatalf("rows left = %d err=%v", left, err)
	}
}
