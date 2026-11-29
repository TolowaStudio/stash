package brain

import (
	"strings"
	"testing"
)

func TestScrubStaleHostingNotes(t *testing.T) {
	in := `T-IV DevCo site: t4devco.com. Vercel project: prj_x. DNS still on Webflow — cutover to Vercel is pending. Stack: Next.js 16 / Sanity.`
	want := `T-IV DevCo site: t4devco.com. Stack: Next.js 16 / Sanity.`
	if got := ScrubStaleHostingNotes(in); got != want {
		t.Fatalf("got %q want %q", got, want)
	}

	gallery := `Tolowa Gallery storefront. Runtime is leaving Cloudflare Workers/OpenNext/R2 for Cloud Run + GCS. WIP, not a live shop.`
	if got := ScrubStaleHostingNotes(gallery); !strings.Contains(got, "WIP") || strings.Contains(strings.ToLower(got), "cloudflare") {
		t.Fatalf("expected gallery scrub without Cloudflare migration note, got %q", got)
	}
}
