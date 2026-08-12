// Package feed implements three feed-generation strategies — push (fan-out-on-write),
// pull (fan-out-on-read), and hybrid — over the same social graph and post store, and
// measures the real cost of each rather than asserting it.
package feed

import (
	"sort"
	"sync"
	"time"

	"feedlab/internal/socialgraph"
)

// Strategy selects how a feed is produced.
type Strategy string

const (
	StrategyPush   Strategy = "push"
	StrategyPull   Strategy = "pull"
	StrategyHybrid Strategy = "hybrid"
)

// PostID identifies a post.
type PostID int

// Post is a single feed item.
type Post struct {
	ID        PostID             `json:"id"`
	Author    socialgraph.UserID `json:"author"`
	CreatedAt time.Time          `json:"createdAt"`
	Seq       int                `json:"-"`
}

// Metrics reports the real, measured cost of an operation — never a simulated number.
type Metrics struct {
	WriteOps int           `json:"writeOps"`
	ReadOps  int           `json:"readOps"`
	Elapsed  time.Duration `json:"elapsedNanos"`
}

// Store holds posts and precomputed ("pushed") feeds over a fixed social graph.
type Store struct {
	mu         sync.Mutex
	graph      *socialgraph.Graph
	feedCap    int
	nextID     PostID
	nextSeq    int
	posts      map[PostID]Post
	byAuthor   map[socialgraph.UserID][]PostID // every post the author wrote, oldest first
	pushedFeed map[socialgraph.UserID][]PostID // precomputed feed entries pushed to this user, oldest first, capped
}

// NewStore creates an empty post store over graph. feedCap bounds how many pushed
// feed entries a single user's precomputed feed retains, matching how real systems
// (e.g. Twitter's ~800-item cap) avoid unbounded memory growth for push fan-out.
func NewStore(graph *socialgraph.Graph, feedCap int) *Store {
	return &Store{
		graph:      graph,
		feedCap:    feedCap,
		posts:      make(map[PostID]Post),
		byAuthor:   make(map[socialgraph.UserID][]PostID),
		pushedFeed: make(map[socialgraph.UserID][]PostID),
	}
}

// CreatePost records a new post by author and, depending on strategy, fans it out to
// followers' precomputed feeds immediately (Push), never (Pull), or only if author
// isn't a celebrity (Hybrid — celebrity posts are always served via a live pull
// instead, since pushing them to every follower is what makes naive Push expensive).
// WriteOps in the returned Metrics is the real number of feed-list writes performed.
func (s *Store) CreatePost(author socialgraph.UserID, strategy Strategy) (Post, Metrics) {
	start := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	id := s.nextID
	s.nextID++
	seq := s.nextSeq
	s.nextSeq++
	p := Post{ID: id, Author: author, CreatedAt: time.Now(), Seq: seq}
	s.posts[id] = p
	s.byAuthor[author] = append(s.byAuthor[author], id)

	writeOps := 0
	switch strategy {
	case StrategyPush:
		writeOps = s.fanOut(author, id)
	case StrategyHybrid:
		if !s.graph.IsCelebrity(author) {
			writeOps = s.fanOut(author, id)
		}
	case StrategyPull:
		// No fan-out: followers will pull this post at read time.
	}

	return p, Metrics{WriteOps: writeOps, Elapsed: time.Since(start)}
}

func (s *Store) fanOut(author socialgraph.UserID, id PostID) int {
	followers := s.graph.FollowersOf(author)
	for _, f := range followers {
		list := append(s.pushedFeed[f], id)
		if len(list) > s.feedCap {
			list = list[len(list)-s.feedCap:]
		}
		s.pushedFeed[f] = list
	}
	return len(followers)
}

// GetFeed produces user's feed under strategy, sorted newest-first and capped at
// limit (0 = unlimited). ReadOps in the returned Metrics is the real number of
// underlying post-lists merged to build the result: 1 for Push (a single
// precomputed list), one per followee for Pull, and 1 + (celebrity followees) for
// Hybrid — which is why hybrid read cost stays small even for users who follow
// thousands of accounts, as long as few of them are celebrities.
func (s *Store) GetFeed(user socialgraph.UserID, strategy Strategy, limit int) ([]Post, Metrics) {
	start := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	var ids []PostID
	readOps := 0

	switch strategy {
	case StrategyPush:
		ids = append(ids, s.pushedFeed[user]...)
		readOps = 1
	case StrategyPull:
		for _, followee := range s.graph.FollowingOf(user) {
			ids = append(ids, s.byAuthor[followee]...)
			readOps++
		}
	case StrategyHybrid:
		ids = append(ids, s.pushedFeed[user]...)
		readOps = 1
		for _, followee := range s.graph.FollowingOf(user) {
			if s.graph.IsCelebrity(followee) {
				ids = append(ids, s.byAuthor[followee]...)
				readOps++
			}
		}
	}

	posts := make([]Post, 0, len(ids))
	for _, id := range ids {
		posts = append(posts, s.posts[id])
	}
	sort.Slice(posts, func(i, j int) bool { return posts[i].Seq > posts[j].Seq })
	if limit > 0 && len(posts) > limit {
		posts = posts[:limit]
	}
	return posts, Metrics{ReadOps: readOps, Elapsed: time.Since(start)}
}
