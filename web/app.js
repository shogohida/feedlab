const state = {
  poster: null,
  graphSample: null,
  followerPositions: [],
  totals: { push: 0, pull: 0, hybrid: 0 },
};

const SVG_NS = "http://www.w3.org/2000/svg";
const CX = 250;
const CY = 250;
const RADIUS = 190;

async function api(path, opts) {
  const res = await fetch(path, opts);
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

function makeCircle(x, y, r, fill) {
  const c = document.createElementNS(SVG_NS, "circle");
  c.setAttribute("cx", x);
  c.setAttribute("cy", y);
  c.setAttribute("r", r);
  c.setAttribute("fill", fill);
  return c;
}

function makeLine(x1, y1, x2, y2) {
  const l = document.createElementNS(SVG_NS, "line");
  l.setAttribute("x1", x1);
  l.setAttribute("y1", y1);
  l.setAttribute("x2", x2);
  l.setAttribute("y2", y2);
  l.setAttribute("stroke", "var(--edge)");
  l.setAttribute("stroke-width", "1.5");
  return l;
}

function renderGraph() {
  const svg = document.getElementById("graph-svg");
  svg.innerHTML = "";
  if (!state.graphSample) return;

  const { sampleFollowers, totalFollowers, isCelebrity } = state.graphSample;
  const n = sampleFollowers.length;
  state.followerPositions = [];

  sampleFollowers.forEach((_, i) => {
    const angle = (2 * Math.PI * i) / Math.max(n, 1);
    const fx = CX + RADIUS * Math.cos(angle);
    const fy = CY + RADIUS * Math.sin(angle);
    state.followerPositions.push([fx, fy]);
    svg.appendChild(makeLine(CX, CY, fx, fy));
  });
  sampleFollowers.forEach((_, i) => {
    const [fx, fy] = state.followerPositions[i];
    svg.appendChild(makeCircle(fx, fy, 6, "var(--good)"));
  });
  svg.appendChild(makeCircle(CX, CY, isCelebrity ? 15 : 10, isCelebrity ? "var(--warn)" : "var(--accent)"));

  document.getElementById("sample-note").innerHTML =
    `Showing <b>${n}</b> of <b>${totalFollowers.toLocaleString()}</b> followers` +
    (isCelebrity ? " — this account is a celebrity" : "");
}

function animatePulses() {
  const svg = document.getElementById("graph-svg");
  state.followerPositions.forEach(([fx, fy], i) => {
    const dot = document.createElementNS(SVG_NS, "circle");
    dot.setAttribute("r", "4");
    dot.setAttribute("fill", "var(--bad)");
    const anim = document.createElementNS(SVG_NS, "animateMotion");
    anim.setAttribute("dur", "0.6s");
    anim.setAttribute("begin", i * 0.015 + "s");
    anim.setAttribute("fill", "freeze");
    anim.setAttribute("path", `M ${CX},${CY} L ${fx},${fy}`);
    dot.appendChild(anim);
    svg.appendChild(dot);
    setTimeout(() => dot.remove(), i * 15 + 800);
  });
}

function renderPosterInfo() {
  const el = document.getElementById("poster-info");
  if (!state.poster) {
    el.textContent = "No poster selected yet.";
    return;
  }
  const kind = state.graphSample && state.graphSample.isCelebrity ? "celebrity" : "normal user";
  el.innerHTML = `Posting as <b>user #${state.poster.id}</b> (${kind}) — <b>${state.poster.followerCount.toLocaleString()}</b> followers.`;
}

async function pickPoster(kind) {
  let user;
  if (kind === "celebrity") {
    const celebs = await api("/api/users/celebrities");
    user = celebs[Math.floor(Math.random() * celebs.length)];
  } else {
    user = await api("/api/users/sample");
  }
  state.poster = user;
  state.graphSample = await api(`/api/graph/sample?around=${user.id}&n=30`);
  renderGraph();
  renderPosterInfo();
  document.getElementById("publish-btn").disabled = false;
}

function setBar(strategy, writeOps, elapsedNanos, max) {
  document.getElementById(`write-${strategy}`).textContent = writeOps.toLocaleString();
  document.getElementById(`write-${strategy}-ms`).textContent = (elapsedNanos / 1e6).toFixed(3) + " ms";
  const pct = Math.max(2, (writeOps / max) * 100);
  document.getElementById(`bar-${strategy}`).style.width = pct + "%";
}

function renderTotals() {
  const max = Math.max(state.totals.push, state.totals.pull, state.totals.hybrid, 1);
  ["push", "pull", "hybrid"].forEach((s) => {
    document.getElementById(`total-${s}`).textContent = state.totals[s].toLocaleString();
    const pct = Math.max(2, (state.totals[s] / max) * 100);
    document.getElementById(`total-bar-${s}`).style.width = pct + "%";
  });
}

async function publish() {
  if (!state.poster) return;
  const res = await api("/api/posts", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ authorId: state.poster.id }),
  });

  animatePulses();

  const m = res.metrics;
  const max = Math.max(m.push.writeOps, m.pull.writeOps, m.hybrid.writeOps, 1);
  setBar("push", m.push.writeOps, m.push.elapsedNanos, max);
  setBar("pull", m.pull.writeOps, m.pull.elapsedNanos, max);
  setBar("hybrid", m.hybrid.writeOps, m.hybrid.elapsedNanos, max);

  state.totals.push += m.push.writeOps;
  state.totals.pull += m.pull.writeOps;
  state.totals.hybrid += m.hybrid.writeOps;
  renderTotals();

  document.getElementById("peek-btn").disabled = false;
}

async function peekFeed() {
  if (!state.graphSample || state.graphSample.sampleFollowers.length === 0) return;
  const readerId = state.graphSample.sampleFollowers[0];
  const res = await api(`/api/feed/${readerId}`);

  ["push", "pull", "hybrid"].forEach((s) => {
    const list = document.getElementById(`feed-${s}`);
    list.innerHTML = "";
    res[s].posts.forEach((p) => {
      const li = document.createElement("li");
      li.textContent = `post #${p.id} by user ${p.author}`;
      list.appendChild(li);
    });
    document.getElementById(`read-${s}`).textContent = res[s].metrics.readOps.toLocaleString();
    document.getElementById(`read-${s}-ms`).textContent = (res[s].metrics.elapsedNanos / 1e6).toFixed(3) + " ms";
  });

  document.getElementById("reader-note").innerHTML =
    `Feed for follower <b>#${readerId}</b> — same content above, different cost to produce it.`;
}

document.getElementById("pick-normal-btn").addEventListener("click", () => pickPoster("normal"));
document.getElementById("pick-celeb-btn").addEventListener("click", () => pickPoster("celebrity"));
document.getElementById("publish-btn").addEventListener("click", publish);
document.getElementById("peek-btn").addEventListener("click", peekFeed);

pickPoster("normal");
