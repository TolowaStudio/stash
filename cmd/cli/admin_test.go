package main

import (
	"context"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"
)

func TestAdminPurgeHealthProbesFlags(t *testing.T) {
	c := adminPurgeHealthProbesCommand()
	have := map[string]bool{}
	for _, f := range c.Flags {
		for _, n := range f.Names() {
			have[n] = true
		}
	}
	for _, n := range []string{"namespace", "backup", "dry-run", "apply"} {
		if !have[n] {
			t.Errorf("flag --%s not registered", n)
		}
	}
	for _, f := range c.Flags {
		if sf, ok := f.(*cli.StringFlag); ok && sf.Name == "namespace" && sf.Value != "/system/healthcheck" {
			t.Errorf("namespace default = %q, want /system/healthcheck", sf.Value)
		}
	}
}

func TestAdminPurgeHealthProbesRequiresBackupWhenApplying(t *testing.T) {
	c := adminPurgeHealthProbesCommand()
	err := c.Run(context.Background(), []string{"purge-health-probes", "--apply"})
	if err == nil {
		t.Fatal("expected error when --apply is set without --backup")
	}
	if !strings.Contains(err.Error(), "backup") {
		t.Fatalf("expected backup validation error, got: %v", err)
	}
}

func TestAdminPurgeHealthProbesDryRunDefaultsTrue(t *testing.T) {
	c := adminPurgeHealthProbesCommand()
	var gotDryRun bool
	c.Action = func(_ context.Context, cmd *cli.Command) error {
		gotDryRun = resolveDryRun(cmd.Bool("dry-run"), cmd.Bool("apply"))
		return nil
	}
	if err := c.Run(context.Background(), []string{"purge-health-probes"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !gotDryRun {
		t.Fatal("expected dry-run to default to true when no flags are passed")
	}

	if err := c.Run(context.Background(), []string{"purge-health-probes", "--apply"}); err != nil {
		t.Fatalf("unexpected error with --apply: %v", err)
	}
	if gotDryRun {
		t.Fatal("expected --apply to override --dry-run default")
	}
}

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
}

func TestAdminMergeNamespaceFlags(t *testing.T) {
	c := adminMergeNamespaceCommand()
	have := map[string]bool{}
	for _, f := range c.Flags {
		for _, n := range f.Names() {
			have[n] = true
		}
	}
	for _, n := range []string{"from", "into", "dry-run", "apply"} {
		if !have[n] {
			t.Errorf("flag --%s not registered", n)
		}
	}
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
