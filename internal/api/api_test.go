package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"feedlab/internal/socialgraph"
)

func testAPI() (*API, *socialgraph.Graph) {
	g := socialgraph.NewSynthetic(socialgraph.DefaultConfig())
	return New(g, 800), g
}

func postJSON(t *testing.T, handler http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestHandleCreatePost_CelebrityShowsCostGapBetweenPushAndHybrid(t *testing.T) {
	a, g := testAPI()
	celeb := g.Celebrities()[0]

	rec := postJSON(t, a.Routes(), "/api/posts", createPostRequest{AuthorID: int(celeb)})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Metrics strategyMetrics `json:"metrics"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if resp.Metrics.Push.WriteOps != g.FollowerCount(celeb) {
		t.Fatalf("push WriteOps = %d, want %d", resp.Metrics.Push.WriteOps, g.FollowerCount(celeb))
	}
	if resp.Metrics.Hybrid.WriteOps != 0 {
		t.Fatalf("hybrid WriteOps for a celebrity = %d, want 0", resp.Metrics.Hybrid.WriteOps)
	}
	if resp.Metrics.Pull.WriteOps != 0 {
		t.Fatalf("pull WriteOps = %d, want 0", resp.Metrics.Pull.WriteOps)
	}
}

func TestHandleGetFeed_SameContentAcrossAllThreeStrategies(t *testing.T) {
	a, g := testAPI()
	celeb := g.Celebrities()[0]
	follower := g.FollowersOf(celeb)[0]
	routes := a.Routes()

	postJSON(t, routes, "/api/posts", createPostRequest{AuthorID: int(celeb)})
	postJSON(t, routes, "/api/posts", createPostRequest{AuthorID: int(celeb)})

	req := httptest.NewRequest(http.MethodGet, "/api/feed/"+strconv.Itoa(int(follower)), nil)
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Push   feedResult `json:"push"`
		Pull   feedResult `json:"pull"`
		Hybrid feedResult `json:"hybrid"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if len(resp.Push.Posts) != 2 || len(resp.Pull.Posts) != 2 || len(resp.Hybrid.Posts) != 2 {
		t.Fatalf("expected 2 posts under every strategy, got push=%d pull=%d hybrid=%d",
			len(resp.Push.Posts), len(resp.Pull.Posts), len(resp.Hybrid.Posts))
	}
	if resp.Push.Posts[0].ID != resp.Pull.Posts[0].ID || resp.Push.Posts[0].ID != resp.Hybrid.Posts[0].ID {
		t.Fatalf("feed content differs across strategies: push=%v pull=%v hybrid=%v", resp.Push.Posts, resp.Pull.Posts, resp.Hybrid.Posts)
	}
}

func TestHandleGraphSample_ReportsTrueTotalBeyondSample(t *testing.T) {
	a, g := testAPI()
	celeb := g.Celebrities()[0]

	req := httptest.NewRequest(http.MethodGet, "/api/graph/sample?around="+strconv.Itoa(int(celeb))+"&n=10", nil)
	rec := httptest.NewRecorder()
	a.Routes().ServeHTTP(rec, req)

	var resp graphSampleResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(resp.SampleFollowers) != 10 {
		t.Fatalf("expected a 10-item sample, got %d", len(resp.SampleFollowers))
	}
	if resp.TotalFollowers != g.FollowerCount(celeb) {
		t.Fatalf("TotalFollowers = %d, want %d", resp.TotalFollowers, g.FollowerCount(celeb))
	}
	if !resp.IsCelebrity {
		t.Fatalf("expected IsCelebrity = true for %d", celeb)
	}
}

func TestHandleSampleUser_NeverReturnsACelebrity(t *testing.T) {
	a, g := testAPI()

	for i := 0; i < 20; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/users/sample", nil)
		rec := httptest.NewRecorder()
		a.Routes().ServeHTTP(rec, req)

		var resp userSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if g.IsCelebrity(resp.ID) {
			t.Fatalf("sample user %d is a celebrity", resp.ID)
		}
	}
}

func TestHandleCelebrities_MatchesGraphCelebrities(t *testing.T) {
	a, g := testAPI()

	req := httptest.NewRequest(http.MethodGet, "/api/users/celebrities", nil)
	rec := httptest.NewRecorder()
	a.Routes().ServeHTTP(rec, req)

	var resp []userSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(resp) != len(g.Celebrities()) {
		t.Fatalf("returned %d celebrities, graph has %d", len(resp), len(g.Celebrities()))
	}
}
