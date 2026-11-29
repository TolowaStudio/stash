package brain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// DedupeManifest is the SHOP-102 duplicate-namespace plan: merges (src into dst,
// no memory deletion) plus optional description replacements.
type DedupeManifest struct {
	Merges []struct {
		Src string `json:"src"`
		Dst string `json:"dst"`
	} `json:"merges"`
	DescriptionPatches []struct {
		Slug        string `json:"slug"`
		Description string `json:"description"`
	} `json:"description_patches"`
	ScrubDescriptions []string `json:"scrub_descriptions"`
}

// MemoryRowCounts aggregates row counts across memory-bearing tables.
type MemoryRowCounts struct {
	Episodes      int64 `json:"episodes"`
	Facts         int64 `json:"facts"`
	Relationships int64 `json:"relationships"`
}

func (m MemoryRowCounts) Total() int64 {
	return m.Episodes + m.Facts + m.Relationships
}

// CountMemoryRows returns global memory row totals used to verify merge safety.
func (b *Brain) CountMemoryRows(ctx context.Context) (MemoryRowCounts, error) {
	var c MemoryRowCounts
	for table, dest := range map[string]*int64{
		"episodes":      &c.Episodes,
		"facts":         &c.Facts,
		"relationships": &c.Relationships,
	} {
		if err := b.pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s", table)).Scan(dest); err != nil {
			return c, fmt.Errorf("count %s: %w", table, err)
		}
	}
	return c, nil
}

// ApplyDedupeManifest performs manifest merges and description updates atomically
// per step. When dryRun is true, no database writes occur.
type DedupeReport struct {
	DryRun           bool            `json:"dry_run"`
	Before           MemoryRowCounts `json:"before"`
	After            MemoryRowCounts `json:"after"`
	Merges           []*MergeResult  `json:"merges,omitempty"`
	SkippedMerges    []string        `json:"skipped_merges,omitempty"`
	DescriptionEdits []string        `json:"description_edits,omitempty"`
}

func LoadDedupeManifest(path string) (*DedupeManifest, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m DedupeManifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (b *Brain) ApplyDedupeManifest(ctx context.Context, m *DedupeManifest, dryRun bool) (*DedupeReport, error) {
	before, err := b.CountMemoryRows(ctx)
	if err != nil {
		return nil, err
	}
	report := &DedupeReport{DryRun: dryRun, Before: before}

	for _, pair := range m.Merges {
		if dryRun {
			report.SkippedMerges = append(report.SkippedMerges, fmt.Sprintf("%s -> %s", pair.Src, pair.Dst))
			continue
		}
		res, err := b.MergeNamespace(ctx, pair.Src, pair.Dst)
		if err != nil {
			return report, fmt.Errorf("merge %s into %s: %w", pair.Src, pair.Dst, err)
		}
		report.Merges = append(report.Merges, res)
	}

	for _, slug := range m.ScrubDescriptions {
		ns, err := b.GetNamespace(ctx, slug)
		if err != nil {
			if errors.Is(err, ErrNamespaceNotFound) {
				continue
			}
			return report, err
		}
		scrubbed := ScrubStaleHostingNotes(ns.Description)
		if scrubbed == ns.Description {
			continue
		}
		if dryRun {
			report.DescriptionEdits = append(report.DescriptionEdits, fmt.Sprintf("%s (scrub)", slug))
			continue
		}
		if err := b.UpdateNamespaceDescription(ctx, slug, nil, &scrubbed); err != nil {
			return report, err
		}
		report.DescriptionEdits = append(report.DescriptionEdits, slug)
	}

	for _, patch := range m.DescriptionPatches {
		if dryRun {
			report.DescriptionEdits = append(report.DescriptionEdits, fmt.Sprintf("%s (patch)", patch.Slug))
			continue
		}
		desc := patch.Description
		if err := b.UpdateNamespaceDescription(ctx, patch.Slug, nil, &desc); err != nil {
			return report, err
		}
		report.DescriptionEdits = append(report.DescriptionEdits, patch.Slug)
	}

	after, err := b.CountMemoryRows(ctx)
	if err != nil {
		return nil, err
	}
	report.After = after
	if !dryRun && report.Before.Total() != report.After.Total() {
		return report, fmt.Errorf("memory row total changed: before=%d after=%d", report.Before.Total(), report.After.Total())
	}
	return report, nil
}
