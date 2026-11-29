package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/alash3al/stash/internal/brain"
	"github.com/urfave/cli/v3"
)

type expireFactsFn func(ctx context.Context, namespace, match string, dryRun bool) (brain.ExpireFactsResult, error)

func adminExpireFactsCommand() *cli.Command {
	return adminExpireFactsCommandWith(nil)
}

func adminExpireFactsCommandWith(runExpire expireFactsFn) *cli.Command {
	return &cli.Command{
		Name:  "expire-facts",
		Usage: "Set valid_until on matching facts (does not delete rows; dry-run unless --apply)",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			fn := runExpire
			if fn == nil {
				fn = func(ctx context.Context, ns, match string, dryRun bool) (brain.ExpireFactsResult, error) {
					return getBootstrap(cmd).Brain.ExpireFacts(ctx, ns, match, dryRun)
				}
			}
			return runAdminExpireFactsCmd(ctx, cmd, fn)
		},
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Usage: "Namespace path (required)", Required: true},
			&cli.StringFlag{Name: "match", Usage: "Substring match on fact content"},
			&cli.BoolFlag{Name: "dry-run", Value: true, Usage: "Only count matches (default true)"},
			&cli.BoolFlag{Name: "apply", Usage: "Apply expiry (overrides --dry-run)"},
		},
	}
}

// resolveDryRun: --apply or --dry-run=false turns dry-run off.
func resolveDryRun(dryRunFlag, apply bool) bool {
	return dryRunFlag && !apply
}

func runAdminExpireFactsCmd(ctx context.Context, cmd *cli.Command, runExpire expireFactsFn) error {
	namespace := cmd.String("namespace")
	if namespace == "" {
		return fmt.Errorf("--namespace is required")
	}

	match := cmd.String("match")
	dryRun := resolveDryRun(cmd.Bool("dry-run"), cmd.Bool("apply"))

	result, err := runExpire(ctx, namespace, match, dryRun)
	if len(result.ExpiredIDs) > 0 {
		fmt.Printf("expired ids (undo: UPDATE facts SET valid_until = NULL WHERE id = ANY('{%s}')): %v\n", joinIDs(result.ExpiredIDs), result.ExpiredIDs)
	}
	if err != nil {
		return err
	}

	if dryRun {
		fmt.Printf("matched %d fact(s) in %s (dry-run; pass --apply to set valid_until)\n", result.Matched, namespace)
	} else {
		fmt.Printf("expired %d of %d matched fact(s) in %s\n", result.Expired, result.Matched, namespace)
	}

	return printJSON(result)
}

func joinIDs(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ",")
}
