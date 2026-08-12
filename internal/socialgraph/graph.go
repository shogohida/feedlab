// Package socialgraph generates and queries a synthetic follow-graph used to make
// the fan-out cost of push/pull feed strategies measurable against a realistic,
// skewed follower distribution rather than a toy handful of users.
package socialgraph

import "sort"

// UserID identifies a synthetic user in the graph.
type UserID int

// Graph is a directed follow graph: an edge u -> v means u follows v.
type Graph struct {
	following          map[UserID][]UserID
	followers          map[UserID][]UserID
	celebrityThreshold int
	userCount          int
}

// UserCount returns the total number of synthetic users in the graph.
func (g *Graph) UserCount() int { return g.userCount }

// FollowersOf returns every user who follows u.
func (g *Graph) FollowersOf(u UserID) []UserID { return g.followers[u] }

// FollowingOf returns every user u follows.
func (g *Graph) FollowingOf(u UserID) []UserID { return g.following[u] }

// FollowerCount returns how many users follow u.
func (g *Graph) FollowerCount(u UserID) int { return len(g.followers[u]) }

// IsCelebrity reports whether u's measured follower count meets the celebrity
// threshold — this is derived from the actual graph, not from how it was generated.
func (g *Graph) IsCelebrity(u UserID) bool { return g.FollowerCount(u) >= g.celebrityThreshold }

// Celebrities returns every user whose follower count meets the celebrity threshold,
// sorted by ID for stable output.
func (g *Graph) Celebrities() []UserID {
	var out []UserID
	for u := range g.followers {
		if g.IsCelebrity(u) {
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// SampleFollowers returns up to n of u's followers plus u's true total follower
// count, so callers can render a bounded neighborhood without shipping the whole
// (potentially huge) follower list.
func (g *Graph) SampleFollowers(u UserID, n int) (sample []UserID, total int) {
	all := g.followers[u]
	total = len(all)
	if n >= total {
		return append([]UserID{}, all...), total
	}
	return append([]UserID{}, all[:n]...), total
}
