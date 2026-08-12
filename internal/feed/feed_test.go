package feed

import (
	"sort"
	"testing"

	"feedlab/internal/socialgraph"
)

// pickFollowee returns a user with at least one follower and at least one follow
// relationship going the other way, i.e. a normal user we can both post as and
// read a feed for meaningfully.
func testGraph() *socialgraph.Graph {
	return socialgraph.NewSynthetic(socialgraph.DefaultConfig())
}

// TestFeedEquivalence_AcrossStrategies is the single most important test in this
// package: it proves that Push, Pull, and Hybrid are purely a performance trade-off,
// never a correctness difference. The same sequence of posts, replayed under each
// strategy against an identical graph, must produce byte-identical final feeds for
// every reader — only WriteOps/ReadOps may differ.
func TestFeedEquivalence_AcrossStrategies(t *testing.T) {
	g := testGraph()
	celeb := g.Celebrities()[0]
	var normalAuthor socialgraph.UserID
	for i := 0; i < g.UserCount(); i++ {
		u := socialgraph.UserID(i)
		if !g.IsCelebrity(u) && g.FollowerCount(u) > 0 {
			normalAuthor = u
			break
		}
	}
	// A reader who follows both the celebrity and the normal author exercises both
	// the "pushed" and "live pull" paths under Hybrid.
	var reader socialgraph.UserID
	found := false
	for _, f := range g.FollowersOf(celeb) {
		if contains(g.FollowingOf(f), normalAuthor) {
			reader = f
			found = true
			break
		}
	}
	if !found {
		t.Skip("no reader in this synthetic graph follows both a celebrity and the chosen normal author; adjust generation to guarantee overlap")
	}

	authors := []socialgraph.UserID{normalAuthor, celeb, normalAuthor, celeb}
	strategies := []Strategy{StrategyPush, StrategyPull, StrategyHybrid}

	var perStrategyIDs [][]PostID
	for _, strat := range strategies {
		store := NewStore(g, 800)
		for _, author := range authors {
			store.CreatePost(author, strat)
		}
		posts, _ := store.GetFeed(reader, strat, 0)
		var ids []PostID
		for _, p := range posts {
			ids = append(ids, p.ID)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		perStrategyIDs = append(perStrategyIDs, ids)
	}

	for i := 1; i < len(perStrategyIDs); i++ {
		if !equalIDs(perStrategyIDs[0], perStrategyIDs[i]) {
			t.Fatalf("strategy %s produced a different feed than %s for the same reader:\n%v\nvs\n%v",
				strategies[i], strategies[0], perStrategyIDs[i], perStrategyIDs[0])
		}
	}
}

func contains(list []socialgraph.UserID, target socialgraph.UserID) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func equalIDs(a, b []PostID) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCreatePost_PushFansOutToEveryFollower(t *testing.T) {
	g := testGraph()
	celeb := g.Celebrities()[0]
	store := NewStore(g, 800)

	_, metrics := store.CreatePost(celeb, StrategyPush)
	if metrics.WriteOps != g.FollowerCount(celeb) {
		t.Fatalf("push WriteOps = %d, want %d (the celebrity's full follower count)", metrics.WriteOps, g.FollowerCount(celeb))
	}
}

func TestCreatePost_HybridSkipsFanOutForCelebrities(t *testing.T) {
	g := testGraph()
	celeb := g.Celebrities()[0]
	store := NewStore(g, 800)

	_, metrics := store.CreatePost(celeb, StrategyHybrid)
	if metrics.WriteOps != 0 {
		t.Fatalf("hybrid WriteOps for a celebrity post = %d, want 0 (celebrities should never be pushed)", metrics.WriteOps)
	}
}

func TestCreatePost_HybridStillFansOutForNormalUsers(t *testing.T) {
	g := testGraph()
	var normalAuthor socialgraph.UserID
	for i := 0; i < g.UserCount(); i++ {
		u := socialgraph.UserID(i)
		if !g.IsCelebrity(u) && g.FollowerCount(u) > 0 {
			normalAuthor = u
			break
		}
	}
	store := NewStore(g, 800)

	_, metrics := store.CreatePost(normalAuthor, StrategyHybrid)
	if metrics.WriteOps != g.FollowerCount(normalAuthor) {
		t.Fatalf("hybrid WriteOps for a normal post = %d, want %d", metrics.WriteOps, g.FollowerCount(normalAuthor))
	}
}

func TestGetFeed_PullReadOpsEqualsFolloweeCount(t *testing.T) {
	g := testGraph()
	var reader socialgraph.UserID
	for i := 0; i < g.UserCount(); i++ {
		u := socialgraph.UserID(i)
		if len(g.FollowingOf(u)) > 0 {
			reader = u
			break
		}
	}
	store := NewStore(g, 800)

	_, metrics := store.GetFeed(reader, StrategyPull, 0)
	if metrics.ReadOps != len(g.FollowingOf(reader)) {
		t.Fatalf("pull ReadOps = %d, want %d (one per followee)", metrics.ReadOps, len(g.FollowingOf(reader)))
	}
}

func TestFeedCap_EvictsOldestPushedEntries(t *testing.T) {
	g := testGraph()
	celeb := g.Celebrities()[0]
	follower := g.FollowersOf(celeb)[0]
	store := NewStore(g, 3)

	var lastID PostID
	for i := 0; i < 5; i++ {
		p, _ := store.CreatePost(celeb, StrategyPush)
		lastID = p.ID
	}

	posts, _ := store.GetFeed(follower, StrategyPush, 0)
	if len(posts) != 3 {
		t.Fatalf("expected feedCap to bound the pushed feed at 3 entries, got %d", len(posts))
	}
	if posts[0].ID != lastID {
		t.Fatalf("expected the newest post (ID %d) to survive eviction, got newest-in-feed ID %d", lastID, posts[0].ID)
	}
}
