// Package api exposes the feed engine over HTTP. Every "post" action is mirrored
// across three independent stores — one per strategy — so a single user action
// produces a genuine side-by-side comparison: the same post, the same resulting
// feed content, three different measured costs.
package api

import (
	"encoding/json"
	"math/rand"
	"net/http"
	"strconv"

	"feedlab/internal/feed"
	"feedlab/internal/socialgraph"
)

// API wires the social graph and per-strategy feed stores to HTTP handlers.
type API struct {
	graph  *socialgraph.Graph
	stores map[feed.Strategy]*feed.Store
}

// New builds an API over graph with a fresh, empty post store per strategy.
func New(graph *socialgraph.Graph, feedCap int) *API {
	return &API{
		graph: graph,
		stores: map[feed.Strategy]*feed.Store{
			feed.StrategyPush:   feed.NewStore(graph, feedCap),
			feed.StrategyPull:   feed.NewStore(graph, feedCap),
			feed.StrategyHybrid: feed.NewStore(graph, feedCap),
		},
	}
}

// Routes returns the HTTP handler for all /api/ endpoints.
func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/posts", a.handleCreatePost)
	mux.HandleFunc("GET /api/feed/{userID}", a.handleGetFeed)
	mux.HandleFunc("GET /api/graph/sample", a.handleGraphSample)
	mux.HandleFunc("GET /api/users/celebrities", a.handleCelebrities)
	mux.HandleFunc("GET /api/users/sample", a.handleSampleUser)
	return mux
}

type createPostRequest struct {
	AuthorID int `json:"authorId"`
}

type strategyMetrics struct {
	Push   feed.Metrics `json:"push"`
	Pull   feed.Metrics `json:"pull"`
	Hybrid feed.Metrics `json:"hybrid"`
}

func (a *API) handleCreatePost(w http.ResponseWriter, r *http.Request) {
	var req createPostRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	author := socialgraph.UserID(req.AuthorID)
	if author < 0 || int(author) >= a.graph.UserCount() {
		http.Error(w, "unknown authorId", http.StatusBadRequest)
		return
	}

	post, pushMetrics := a.stores[feed.StrategyPush].CreatePost(author, feed.StrategyPush)
	_, pullMetrics := a.stores[feed.StrategyPull].CreatePost(author, feed.StrategyPull)
	_, hybridMetrics := a.stores[feed.StrategyHybrid].CreatePost(author, feed.StrategyHybrid)

	writeJSON(w, http.StatusOK, map[string]any{
		"post":                post,
		"authorIsCelebrity":   a.graph.IsCelebrity(author),
		"authorFollowerCount": a.graph.FollowerCount(author),
		"metrics":             strategyMetrics{Push: pushMetrics, Pull: pullMetrics, Hybrid: hybridMetrics},
	})
}

type feedResult struct {
	Posts   []feed.Post  `json:"posts"`
	Metrics feed.Metrics `json:"metrics"`
}

func (a *API) handleGetFeed(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("userID"))
	if err != nil {
		http.Error(w, "invalid userID", http.StatusBadRequest)
		return
	}
	user := socialgraph.UserID(id)

	pushPosts, pushMetrics := a.stores[feed.StrategyPush].GetFeed(user, feed.StrategyPush, 50)
	pullPosts, pullMetrics := a.stores[feed.StrategyPull].GetFeed(user, feed.StrategyPull, 50)
	hybridPosts, hybridMetrics := a.stores[feed.StrategyHybrid].GetFeed(user, feed.StrategyHybrid, 50)

	writeJSON(w, http.StatusOK, map[string]any{
		"push":   feedResult{Posts: pushPosts, Metrics: pushMetrics},
		"pull":   feedResult{Posts: pullPosts, Metrics: pullMetrics},
		"hybrid": feedResult{Posts: hybridPosts, Metrics: hybridMetrics},
	})
}

type graphSampleResponse struct {
	Center         socialgraph.UserID   `json:"center"`
	IsCelebrity    bool                 `json:"isCelebrity"`
	TotalFollowers int                  `json:"totalFollowers"`
	SampleFollowers []socialgraph.UserID `json:"sampleFollowers"`
}

func (a *API) handleGraphSample(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.URL.Query().Get("around"))
	if err != nil {
		http.Error(w, "invalid around", http.StatusBadRequest)
		return
	}
	n := 30
	if nStr := r.URL.Query().Get("n"); nStr != "" {
		if parsed, err := strconv.Atoi(nStr); err == nil && parsed > 0 {
			n = parsed
		}
	}
	user := socialgraph.UserID(id)
	sample, total := a.graph.SampleFollowers(user, n)
	writeJSON(w, http.StatusOK, graphSampleResponse{
		Center:          user,
		IsCelebrity:     a.graph.IsCelebrity(user),
		TotalFollowers:  total,
		SampleFollowers: sample,
	})
}

type userSummary struct {
	ID            socialgraph.UserID `json:"id"`
	FollowerCount int                `json:"followerCount"`
}

func (a *API) handleCelebrities(w http.ResponseWriter, r *http.Request) {
	var out []userSummary
	for _, c := range a.graph.Celebrities() {
		out = append(out, userSummary{ID: c, FollowerCount: a.graph.FollowerCount(c)})
	}
	writeJSON(w, http.StatusOK, out)
}

// handleSampleUser returns a random non-celebrity user with at least one follower,
// so the demo always has something to visualize when the visitor picks "post as a
// normal user."
func (a *API) handleSampleUser(w http.ResponseWriter, r *http.Request) {
	for attempts := 0; attempts < 500; attempts++ {
		id := socialgraph.UserID(rand.Intn(a.graph.UserCount()))
		if a.graph.IsCelebrity(id) || a.graph.FollowerCount(id) == 0 {
			continue
		}
		writeJSON(w, http.StatusOK, userSummary{ID: id, FollowerCount: a.graph.FollowerCount(id)})
		return
	}
	http.Error(w, "could not find a sample user", http.StatusInternalServerError)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
