import "./style.css";

type Health = { service: string; status: string; components: string[] };
type Revision = { id: string; status: string; version: number; plan_hash?: string };
type Job = { id: string; status: string; progress: number };

const app = document.querySelector<HTMLDivElement>("#app")!;
let revision: Revision | null = null;
let job: Job | null = null;
const logLines: string[] = [];

function fixed(value: number): string {
  return value.toFixed(6);
}

function revisionFixture() {
  return {
    target: "Cyprinus-target-A",
    algorithm_version: "curve-quantifier-v1",
    samples: [{ id: "sample-1", collection_id: "river-north-001", extraction_batch: "ext-2026-08", inhibition_reference: "20.000000" }],
    criteria: {
      baseline_start: 1, baseline_end: 5, fluorescence_threshold: "5.000000", confirm_cycles: 2, max_cycle: 40,
      cutoff_cycle: "35.000000", positive_cq_min: "10.000000", positive_cq_max: "28.000000",
      inhibition_max_delta: "2.000000", max_detection_cq: "35.000000", detection_min_replicates: 2,
      standard_slope_min: "1.000000", standard_slope_max: "4.000000", standard_r2_min: "0.950000",
    },
    wells: [
      ["A1", "sample-1", "SAMPLE_TARGET", 0], ["A2", "sample-1", "SAMPLE_TARGET", 0], ["A3", "sample-1", "SAMPLE_TARGET", 0],
      ["A4", "sample-1", "SAMPLE_INHIBITION", 0], ["B1", "", "EXTRACTION_BLANK", 0], ["B2", "", "NO_TEMPLATE_BLANK", 0],
      ["B3", "", "POSITIVE_CONTROL", 0], ["C1", "", "STANDARD", 1], ["C2", "", "STANDARD", 1], ["C3", "", "STANDARD", 2],
      ["C4", "", "STANDARD", 2], ["D1", "", "STANDARD", 3], ["D2", "", "STANDARD", 3], ["D3", "", "STANDARD", 4], ["D4", "", "STANDARD", 4],
    ].map(([well, sample_id, role, concentration_level]) => ({ well, sample_id, role, concentration_level, channel: "FAM", primer_lot: "primer-lot-42" })),
  };
}

function targetCq(well: string): number {
  const standard: Record<string, number> = { C1: 14, C2: 14, C3: 16, C4: 16, D1: 18, D2: 18, D3: 20, D4: 20 };
  if (standard[well]) return standard[well];
  if (well === "B3" || well === "A4") return 20;
  if (well === "A1" || well === "A2") return 25;
  return 0;
}

function readingBatch(revisionID: string) {
  const readings = [];
  for (const well of revisionFixture().wells.map((w) => w.well)) {
    const cq = targetCq(well);
    for (let cycle = 1; cycle <= 40; cycle++) {
      const base = 10;
      const signal = cq === 0 || cycle < cq ? base + cycle * 0.05 : base + 5 + (cycle - cq) * 0.8;
      readings.push({ revision_id: revisionID, instrument_run: "demo-run", well, cycle, channel: "FAM", fluorescence: fixed(signal) });
    }
  }
  return readings;
}

async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, { ...init, headers: { "content-type": "application/json", ...(init?.headers ?? {}) } });
  const text = await response.text();
  const body = text ? JSON.parse(text) : null;
  if (!response.ok) throw new Error(body?.error?.code ?? response.statusText);
  return body as T;
}

function remember(line: string) {
  logLines.unshift(`${new Date().toLocaleTimeString()} ${line}`);
  logLines.splice(8);
  render();
}

async function createRevision() {
  revision = await api<Revision>("/api/assays", { method: "POST", body: JSON.stringify(revisionFixture()) });
  remember(`created ${revision.id}`);
}

async function postState(action: string) {
  if (!revision) return;
  revision = await api<Revision>(`/api/revisions/${revision.id}${action}`, { method: "POST", body: JSON.stringify({ expected_version: revision.version }) });
  remember(`${action.replace(":", "")} -> ${revision.status}`);
}

async function uploadReadings() {
  if (!revision) return;
  const stats = await api<{ accepted: number; rejected: number }>(`/api/revisions/${revision.id}/fluorescence:batch`, {
    method: "POST", body: JSON.stringify(readingBatch(revision.id)),
  });
  remember(`uploaded ${stats.accepted} readings, ${stats.rejected} rejected`);
}

async function analyzeRevision() {
  if (!revision) return;
  job = await api<Job>(`/api/revisions/${revision.id}:analyze`, { method: "POST", body: JSON.stringify({ expected_version: revision.version }) });
  remember(`queued ${job.id}`);
  for (let i = 0; i < 20; i++) {
    await new Promise((resolve) => setTimeout(resolve, 250));
    job = await api<Job>(`/api/jobs/${job.id}`);
    if (job.status === "COMPLETED" || job.status === "FAILED") break;
  }
  revision = await api<Revision>(`/api/revisions/${revision.id}`);
  remember(`analysis ${job.status}`);
}

async function inspectResults() {
  if (!revision) return;
  const calls = await api<Array<{ sample_id: string; outcome: string }>>(`/api/revisions/${revision.id}/calls`);
  const quality = await api<{ passed: boolean }>(`/api/revisions/${revision.id}/quality`);
  remember(`quality ${quality.passed ? "passed" : "failed"}, ${calls.map((c) => `${c.sample_id}:${c.outcome}`).join(",")}`);
}

async function downloadEvidence() {
  if (!revision) return;
  const archive = await api<{ revision: { id: string } }>(`/api/revisions/${revision.id}/evidence`);
  remember(`evidence ready for ${archive.revision.id}`);
}

async function loadHealth() {
  render(await api<Health>("/api/health"));
}

function render(health?: Health) {
  app.innerHTML = `
    <section class="workspace">
      <header>
        <div>
          <p class="eyebrow">${health?.service ?? "aquatic-genetic-target-evidence-vault"}</p>
          <h1>水体环境遗传物质靶标检测试验鉴证工作台</h1>
        </div>
        <span class="badge">${health?.status ?? "local"}</span>
      </header>
      <main class="grid">
        <section class="panel">
          <h2>Revision</h2>
          <dl><dt>ID</dt><dd>${revision?.id ?? "-"}</dd><dt>Status</dt><dd>${revision?.status ?? "-"}</dd><dt>Version</dt><dd>${revision?.version ?? "-"}</dd></dl>
          <div class="actions">
            <button id="create">Create</button><button id="freeze" ${!revision ? "disabled" : ""}>Freeze</button>
            <button id="start" ${!revision ? "disabled" : ""}>Start</button><button id="upload" ${!revision ? "disabled" : ""}>Upload</button>
            <button id="finish" ${!revision ? "disabled" : ""}>Finish</button><button id="analyze" ${!revision ? "disabled" : ""}>Analyze</button>
            <button id="results" ${!revision ? "disabled" : ""}>Results</button><button id="evidence" ${!revision ? "disabled" : ""}>Evidence</button>
          </div>
        </section>
        <section class="panel"><h2>Live Components</h2><ul>${(health?.components ?? []).map((component) => `<li>${component}</li>`).join("")}</ul></section>
        <section class="panel log"><h2>Event Stream</h2><ol>${logLines.map((line) => `<li>${line}</li>`).join("")}</ol></section>
      </main>
    </section>`;
  document.querySelector("#create")?.addEventListener("click", () => createRevision().catch((e) => remember(e.message)));
  document.querySelector("#freeze")?.addEventListener("click", () => postState(":freeze").catch((e) => remember(e.message)));
  document.querySelector("#start")?.addEventListener("click", () => postState(":start-ingest").catch((e) => remember(e.message)));
  document.querySelector("#upload")?.addEventListener("click", () => uploadReadings().catch((e) => remember(e.message)));
  document.querySelector("#finish")?.addEventListener("click", () => postState(":finish-ingest").catch((e) => remember(e.message)));
  document.querySelector("#analyze")?.addEventListener("click", () => analyzeRevision().catch((e) => remember(e.message)));
  document.querySelector("#results")?.addEventListener("click", () => inspectResults().catch((e) => remember(e.message)));
  document.querySelector("#evidence")?.addEventListener("click", () => downloadEvidence().catch((e) => remember(e.message)));
}

loadHealth().catch((error: Error) => {
  app.textContent = `无法读取后端状态：${error.message}`;
});
