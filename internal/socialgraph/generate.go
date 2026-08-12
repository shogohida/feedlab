package socialgraph

import "math/rand"

// Config parameterizes synthetic graph generation.
type Config struct {
	UserCount             int
	CelebrityCount        int
	CelebrityMinFollowers int
	CelebrityMaxFollowers int
	CelebrityThreshold    int
	NormalMaxFollowers    int
	Seed                  int64
}

// DefaultConfig produces an 8,000-user network with 4 celebrity accounts
// (4,000-7,000 followers each) and a long tail of normal accounts (mostly
// single digits to a few dozen followers) — enough of a gap for the push-vs-pull
// fan-out cost comparison to be dramatic and honest.
func DefaultConfig() Config {
	return Config{
		UserCount:             8000,
		CelebrityCount:        4,
		CelebrityMinFollowers: 4000,
		CelebrityMaxFollowers: 7000,
		CelebrityThreshold:    1000,
		NormalMaxFollowers:    300,
		Seed:                  42,
	}
}

// NewSynthetic builds a deterministic (seeded) synthetic follow-graph. The first
// CelebrityCount user IDs are seeded with a huge, near-network-wide follower count;
// every other user gets a small, skewed follower count drawn from an exponential
// distribution. IsCelebrity is still derived from the resulting measured follower
// count, not from ID range, so the graph's own shape — not generation shortcuts —
// is what the rest of the package reasons about.
func NewSynthetic(cfg Config) *Graph {
	rng := rand.New(rand.NewSource(cfg.Seed))
	g := &Graph{
		following:          make(map[UserID][]UserID),
		followers:          make(map[UserID][]UserID),
		celebrityThreshold: cfg.CelebrityThreshold,
		userCount:          cfg.UserCount,
	}

	addEdge := func(follower, followee UserID) {
		g.following[follower] = append(g.following[follower], followee)
		g.followers[followee] = append(g.followers[followee], follower)
	}

	// indices is reused across every pickFollowers call and repeatedly re-shuffled
	// in its own prefix via partial Fisher-Yates — O(count) per call instead of the
	// O(UserCount) a fresh rng.Perm(cfg.UserCount) would cost each time. At 8,000
	// users called once per user, the naive version took seconds; this is
	// milliseconds.
	indices := make([]int, cfg.UserCount)
	for i := range indices {
		indices[i] = i
	}

	pickFollowers := func(target UserID, count int) {
		n := cfg.UserCount
		if count > n-1 {
			count = n - 1
		}
		draw := count + 1 // one extra draw in case target lands in the sample
		if draw > n {
			draw = n
		}
		for i := 0; i < draw; i++ {
			j := i + rng.Intn(n-i)
			indices[i], indices[j] = indices[j], indices[i]
		}
		picked := 0
		for i := 0; i < draw && picked < count; i++ {
			candidate := UserID(indices[i])
			if candidate == target {
				continue
			}
			addEdge(candidate, target)
			picked++
		}
	}

	for i := 0; i < cfg.CelebrityCount; i++ {
		celeb := UserID(i)
		count := cfg.CelebrityMinFollowers
		if span := cfg.CelebrityMaxFollowers - cfg.CelebrityMinFollowers; span > 0 {
			count += rng.Intn(span)
		}
		pickFollowers(celeb, count)
	}

	for i := cfg.CelebrityCount; i < cfg.UserCount; i++ {
		count := 1 + int(rng.ExpFloat64()*8)
		if count > cfg.NormalMaxFollowers {
			count = cfg.NormalMaxFollowers
		}
		pickFollowers(UserID(i), count)
	}

	return g
}
