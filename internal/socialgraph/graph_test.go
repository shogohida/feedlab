package socialgraph

import "testing"

// TestNewSynthetic_HasSkewedCelebrityShape is a fixture-regression guard: the whole
// fan-out demo depends on the graph having a small number of celebrities with a huge
// follower count and a long tail of normal users with a small one. If a future change
// to the generator flattens that shape, this test — not just the demo — should fail.
func TestNewSynthetic_HasSkewedCelebrityShape(t *testing.T) {
	cfg := DefaultConfig()
	g := NewSynthetic(cfg)

	celebs := g.Celebrities()
	if len(celebs) < 1 {
		t.Fatalf("expected at least one celebrity, got 0")
	}
	if len(celebs) > 10 {
		t.Fatalf("expected a small number of celebrities, got %d", len(celebs))
	}
	for _, c := range celebs {
		if g.FollowerCount(c) < cfg.CelebrityThreshold {
			t.Fatalf("celebrity %d has %d followers, below the celebrity threshold %d", c, g.FollowerCount(c), cfg.CelebrityThreshold)
		}
	}

	normalTotal, normalOverCap := 0, 0
	for i := 0; i < g.UserCount(); i++ {
		u := UserID(i)
		if g.IsCelebrity(u) {
			continue
		}
		normalTotal++
		if g.FollowerCount(u) > 200 {
			normalOverCap++
		}
	}
	if normalTotal == 0 {
		t.Fatalf("expected non-celebrity users to exist")
	}
	if ratio := float64(normalOverCap) / float64(normalTotal); ratio > 0.05 {
		t.Fatalf("too many non-celebrity users with >200 followers: %d/%d (%.1f%%)", normalOverCap, normalTotal, ratio*100)
	}
}

func TestNewSynthetic_IsDeterministic(t *testing.T) {
	cfg := DefaultConfig()
	g1 := NewSynthetic(cfg)
	g2 := NewSynthetic(cfg)

	for i := 0; i < cfg.UserCount; i++ {
		u := UserID(i)
		if g1.FollowerCount(u) != g2.FollowerCount(u) {
			t.Fatalf("user %d: follower count differs across runs with the same seed (%d vs %d)", u, g1.FollowerCount(u), g2.FollowerCount(u))
		}
	}
}

func TestGraph_SampleFollowers_ReportsTrueTotal(t *testing.T) {
	g := NewSynthetic(DefaultConfig())
	celeb := g.Celebrities()[0]

	sample, total := g.SampleFollowers(celeb, 10)
	if len(sample) != 10 {
		t.Fatalf("expected a 10-item sample, got %d", len(sample))
	}
	if total != g.FollowerCount(celeb) {
		t.Fatalf("total %d does not match FollowerCount %d", total, g.FollowerCount(celeb))
	}
	if total <= 10 {
		t.Fatalf("expected celebrity follower count to exceed the sample size, got %d", total)
	}
}
