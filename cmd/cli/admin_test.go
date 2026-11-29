package main

import (
	"context"
	"testing"

	"github.com/alash3al/stash/internal/brain"
	"github.com/urfave/cli/v3"
)

func TestAdminExpireFactsFlags(t *testing.T) {
	c := adminExpireFactsCommand()
	have := map[string]bool{}
	for _, f := range c.Flags {
		for _, n := range f.Names() {
			have[n] = true
		}
	}
	for _, n := range []string{"namespace", "match", "dry-run", "apply"} {
		if !have[n] {
			t.Errorf("flag --%s not registered", n)
		}
	}
}

func TestAdminExpireFactsRequiresNamespace(t *testing.T) {
	c := adminExpireFactsCommand()
	if err := c.Run(context.Background(), []string{"expire-facts"}); err == nil {
		t.Fatal("expected error without --namespace")
	}
	if err := runAdminExpireFactsCmd(context.Background(), &cli.Command{}, nil); err == nil {
		t.Fatal("expected action check to reject empty namespace")
	}
}

func TestAdminExpireFactsRunDryRunDefaultAndApply(t *testing.T) {
	var gotNS, gotMatch string
	var gotDryRun bool
	stub := func(_ context.Context, ns, match string, dryRun bool) (brain.ExpireFactsResult, error) {
		gotNS, gotMatch, gotDryRun = ns, match, dryRun
		return brain.ExpireFactsResult{Namespace: ns, Match: match, DryRun: dryRun, Matched: 3}, nil
	}

	t.Run("no flags defaults to dry-run true", func(t *testing.T) {
		gotDryRun = false
		c := adminExpireFactsCommandWith(stub)
		if err := c.Run(context.Background(), []string{"expire-facts", "-n", "/system/healthcheck", "--match", "canary"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotNS != "/system/healthcheck" || gotMatch != "canary" || !gotDryRun {
			t.Fatalf("got ns=%q match=%q dryRun=%v; want /system/healthcheck, canary, true", gotNS, gotMatch, gotDryRun)
		}
	})

	t.Run("--apply overrides dry-run default", func(t *testing.T) {
		gotDryRun = true
		c := adminExpireFactsCommandWith(stub)
		if err := c.Run(context.Background(), []string{"expire-facts", "-n", "/system/healthcheck", "--apply"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotDryRun {
			t.Fatal("expected --apply to set dryRun=false")
		}
	})

	t.Run("--dry-run=false turns dry-run off", func(t *testing.T) {
		gotDryRun = true
		c := adminExpireFactsCommandWith(stub)
		if err := c.Run(context.Background(), []string{"expire-facts", "-n", "/system/healthcheck", "--dry-run=false"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotDryRun {
			t.Fatal("expected --dry-run=false to set dryRun=false")
		}
	})
}

func TestResolveDryRun(t *testing.T) {
	cases := []struct{ dry, apply, want bool }{
		{true, false, true},
		{true, true, false},
		{false, false, false},
		{false, true, false},
	}
	for _, c := range cases {
		if got := resolveDryRun(c.dry, c.apply); got != c.want {
			t.Errorf("resolveDryRun(%v,%v)=%v want %v", c.dry, c.apply, got, c.want)
		}
	}
}
