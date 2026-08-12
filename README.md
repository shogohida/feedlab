# feedlab

A live, measured comparison of the three feed-generation strategies real social
networks use — push (fan-out-on-write), pull (fan-out-on-read), and the hybrid most
production systems actually run — including the "celebrity problem" that makes naive
push ruinously expensive.

## Why this project

"Design a news feed" is one of the most commonly asked system-design-interview
questions (Alex Xu's *System Design Interview*, ch. 11; `system-design-primer`'s
Twitter-timeline case study). It's usually answered with a whiteboard diagram and a
verbal description of the trade-off. This project answers it with running code: an
8,000-user synthetic social graph with a realistic skewed follower distribution (a
handful of celebrity accounts, a long tail of normal ones), three real strategy
implementations over it, and a browser demo that measures — never simulates — the
actual cost difference.

Not tied to a résumé line. Like `raftkv` and `inferlab`, this exists to prove systems
fundamentals directly, for general system-design-interview readiness.

## Live demo

```
go run ./cmd/server
# open http://localhost:8080
```

Pick a normal poster or a celebrity poster, publish a post, and watch the real
write-cost bars diverge — then peek at one of their followers' feeds and see that the
content is identical across all three strategies. Only the cost differs.

## Design decisions & trade-offs

- **Push (fan-out-on-write)**: `CreatePost` writes the new post into every follower's
  precomputed feed immediately. Reads are cheap (one list). Writes cost
  `O(followers)` — fine for a normal account, ruinous for a celebrity with thousands
  or millions of followers.
- **Pull (fan-out-on-read)**: `CreatePost` does no fan-out at all. `GetFeed` merges
  every followee's own post list on demand. Writes are free; reads cost
  `O(followees)` every single time, for every reader.
- **Hybrid**: push for normal accounts, but never for celebrities — a celebrity's
  followers instead pull that celebrity's posts live at read time, merged with their
  normal precomputed feed. This is the design real systems converge on, and it's the
  one whose write cost stays flat regardless of who's posting.
- **Feed cap**: pushed feeds are capped (800 entries, matching Twitter's real-world
  cap) so push fan-out doesn't grow unbounded in memory over a long-running server.
- **Real measurement, not simulation**: every `WriteOps`/`ReadOps`/`Elapsed` number in
  the demo comes from actually performing the operation against the in-memory graph
  and post store (`internal/feed`). Nothing is a canned or estimated figure.
- **Synthetic graph, not real social dynamics**: `internal/socialgraph` generates a
  deterministic (seeded) network shaped to make the celebrity problem visible, not to
  model real-world follow behavior.

## Running the tests

```bash
go test ./... -v
```

The most important test is `TestFeedEquivalence_AcrossStrategies` in
`internal/feed/feed_test.go`: it replays the same sequence of posts under all three
strategies and asserts the resulting feed for a shared reader is byte-identical —
proving fan-out strategy is a pure performance trade-off, never a correctness
difference. `internal/socialgraph/graph_test.go` guards the generator's skewed shape
(a small number of celebrities, a long tail of normal accounts) so the whole demo's
premise can't silently drift.

## Known limitations / roadmap

- Single-process, in-memory only — no persistence, no real distribution across
  multiple servers (that's `raftkv`'s and a Dynamo-style store's territory, not this
  project's).
- The synthetic graph is static after startup; there's no simulated churn (new
  follows/unfollows) over time.
- The demo animates push's structural fan-out for intuition on every publish, even
  when the real strategy being measured alongside it (pull/hybrid) did no such thing
  — the bars and numbers next to it are what's real, the animation is illustrative.

## What each package proves

- `internal/socialgraph` — a deterministic, skewed follow-graph generator: a few
  celebrity accounts, a long tail of normal ones, reproducible from a seed.
- `internal/feed` — the three fan-out strategies over a shared post store, with the
  cross-strategy correctness invariant as its core test.
- `internal/api` — HTTP handlers that mirror every write across all three strategies
  simultaneously, so one user action yields a genuine side-by-side comparison.
