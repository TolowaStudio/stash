package brain

import "testing"

func TestHealthProbeContent(t *testing.T) {
	cases := []struct {
		content string
		want    bool
	}{
		{
			"MotionOS memory spine canary mc-canary-1-abc. Ephemeral health probe — safe to forget.",
			true,
		},
		{
			"2026-09-04 Stash health probe: steward write round-trip. Safe to forget.",
			true,
		},
		{
			"On 2026-09-04, a Stash health probe verified the steward write round-trip, confirming it is safe to forget.",
			true,
		},
		{
			"Motionos Memory Spine Canary MC-CANARY-123. Ephemeral health probe — safe to forget.",
			true,
		},
		{
			"Motionos Memory Spine Canary MC-CANARY-123",
			true,
		},
		{"real decision about pricing", false},
		{"mc-canary-episode-unique-/test/foo", false},
		{"Something safe to forget about lunch", false},
	}
	for _, tc := range cases {
		if got := HealthProbeContent(tc.content); got != tc.want {
			t.Errorf("HealthProbeContent(%q) = %v, want %v", tc.content, got, tc.want)
		}
	}
}

func TestPurgeHealthProbes_Validation(t *testing.T) {
	var b Brain
	if _, err := b.PurgeHealthProbes(t.Context(), "/", "", true); err == nil {
		t.Fatal("expected error when prefix is /")
	}
	if _, err := b.PurgeHealthProbes(t.Context(), "invalid-no-slash", "", true); err == nil {
		t.Fatal("expected error for invalid namespace path")
	}
}
