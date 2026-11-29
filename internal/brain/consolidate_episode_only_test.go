package brain

import (
	"context"
	"testing"

	"github.com/alash3al/stash/internal/models"
)

func testEpisodeOnlyConfig() Config {
	cfg := DefaultConfig()
	cfg.EpisodeOnlyNamespacePrefixes = ParseEpisodeOnlyNamespacePrefixes("")
	return cfg
}

func TestNamespaceIsEpisodeOnly_DefaultPrefixes(t *testing.T) {
	cfg := testEpisodeOnlyConfig()

	episodeOnly := []string{
		"/system/healthcheck",
		"/system/healthcheck/mc-canary",
		"/projects/fleet",
		"/projects/fleet/nodes/m2",
	}
	for _, ns := range episodeOnly {
		if !cfg.NamespaceIsEpisodeOnly(ns) {
			t.Errorf("expected episode-only namespace %q", ns)
		}
	}

	consolidate := []string{
		"/projects/x",
		"/projects/stash",
		"/system/other",
		"/",
	}
	for _, ns := range consolidate {
		if cfg.NamespaceIsEpisodeOnly(ns) {
			t.Errorf("expected consolidation namespace %q", ns)
		}
	}
}

func TestNamespaceIsEpisodeOnly_CustomPrefixList(t *testing.T) {
	cfg := Config{
		EpisodeOnlyNamespacePrefixes: []string{"/telemetry", "/projects/fleet/"},
	}
	if !cfg.NamespaceIsEpisodeOnly("/telemetry/run") {
		t.Fatal("expected /telemetry descendant to be episode-only")
	}
	if !cfg.NamespaceIsEpisodeOnly("/projects/fleet") || !cfg.NamespaceIsEpisodeOnly("/projects/fleet/nodes/m2") {
		t.Fatal("expected trailing slash on configured prefix to match both exact and descendant")
	}
	if cfg.NamespaceIsEpisodeOnly("/projects/other") {
		t.Fatal("/projects/other should consolidate when not in prefix list")
	}
}

func TestDefaultConfigIncludesEpisodeOnlyPrefixes(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.RunEpisodesToFactsConsolidation("/system/healthcheck") {
		t.Fatal("DefaultConfig must mark /system/healthcheck episode-only")
	}
	if cfg.RunEpisodesToFactsConsolidation("/projects/fleet") {
		t.Fatal("DefaultConfig must mark /projects/fleet episode-only")
	}
	if !cfg.RunEpisodesToFactsConsolidation("/projects/x") {
		t.Fatal("DefaultConfig must consolidate /projects/x")
	}
}

func TestConsolidateByIDStage1EpisodeOnlyGate(t *testing.T) {
	b := &Brain{config: DefaultConfig()}
	cp := &models.ConsolidationProgress{NamespaceID: 1}

	t.Run("episode-only namespace skips consolidation and advances checkpoint", func(t *testing.T) {
		advanceCalled := false
		res := b.runStage1EpisodesToFacts(
			context.Background(),
			1,
			"/system/healthcheck",
			cp,
			func() bool {
				t.Fatal("reasonerReady must not be called for episode-only namespace")
				return true
			},
			func(context.Context, int64, *models.ConsolidationProgress) (int, []string) {
				advanceCalled = true
				return 5, nil
			},
			func(context.Context, int64, *models.ConsolidationProgress) (int, int, int, int, int, int, []string) {
				t.Fatal("consolidateEpisodesToFacts must not be called for episode-only namespace")
				return 0, 0, 0, 0, 0, 0, nil
			},
		)
		if !advanceCalled || res.episodesRead != 5 || res.factsCreated != 0 {
			t.Fatalf("unexpected stage1 result: advanceCalled=%v res=%+v", advanceCalled, res)
		}
	})

	t.Run("regular namespace consolidates when reasoner is ready", func(t *testing.T) {
		consolidateCalled := false
		res := b.runStage1EpisodesToFacts(
			context.Background(),
			2,
			"/projects/x",
			cp,
			func() bool { return true },
			func(context.Context, int64, *models.ConsolidationProgress) (int, []string) {
				t.Fatal("advanceOnly must not be called for regular namespace")
				return 0, nil
			},
			func(context.Context, int64, *models.ConsolidationProgress) (int, int, int, int, int, int, []string) {
				consolidateCalled = true
				return 2, 1, 4, 3, 0, 0, nil
			},
		)
		if !consolidateCalled || res.factsCreated != 2 || res.episodesRead != 4 || res.llmCalls != 3 {
			t.Fatalf("unexpected stage1 result: consolidateCalled=%v res=%+v", consolidateCalled, res)
		}
	})
}

func TestParseEpisodeOnlyNamespacePrefixes_EmptyUsesDefault(t *testing.T) {
	got := ParseEpisodeOnlyNamespacePrefixes("")
	want := []string{"/system/healthcheck", "/projects/fleet"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestRunEpisodesToFactsConsolidation(t *testing.T) {
	cfg := testEpisodeOnlyConfig()

	if !cfg.RunEpisodesToFactsConsolidation("/projects/x") {
		t.Fatal("episodes in /projects/x must be consolidated into facts")
	}
	if cfg.RunEpisodesToFactsConsolidation("/system/healthcheck") {
		t.Fatal("episodes in /system/healthcheck must never be consolidated into facts")
	}
	if cfg.RunEpisodesToFactsConsolidation("/projects/fleet") {
		t.Fatal("episodes in /projects/fleet must never be consolidated into facts")
	}
}
