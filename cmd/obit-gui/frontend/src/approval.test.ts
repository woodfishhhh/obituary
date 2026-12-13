import assert from "node:assert/strict";
import test from "node:test";
import { aggregateBatchQuotaEviction, approvalReceipt, batchApprovalDetails, batchableProposals, countBuriedResults, formatFailureSummary, proposalDisplayTarget, summarizeBatchApprovalSnapshot, summarizeWatchBurialKinds, watchBurialAllDirs } from "./approval.ts";
import type { Proposal } from "./types.ts";

test("an approval preserves completed, failed and still pending candidate paths", () => {
  const results = [{ ref: "#1", remaining: ["retry"], results: [{ ref: "ok", action: "added" }, { ref: "gone", error: "missing" }, { ref: "retry", error: "unreadable" }] }];
  for (const error of [undefined, "settlement warning"]) {
    const receipt = approvalReceipt({ results, error }, "no reply");
    assert.equal(receipt.partial, true);
    assert.equal(receipt.error, error);
    assert.deepEqual(receipt.rows, [{ ref: "ok", error: undefined, pending: false }, { ref: "gone", error: "missing", pending: false }, { ref: "retry", error: "unreadable", pending: true }]);
  }
  assert.equal(approvalReceipt({ results: [] }, "no reply").error, "no reply");
});

test("batchableProposals includes watch-burial and excludes graveyard-quota or blocked proposals", () => {
  const proposals: Proposal[] = [
    { id: 1, kind: "watch-burial", project: "", createdAt: "", fingerprint: "fp1", candidates: [{ path: "D:\\dl\\old", lifespan: "expired", size: 10 }] },
    { id: 2, kind: "watch-policy", project: "D:\\dl", createdAt: "", fingerprint: "fp2", candidates: [{ path: "D:\\dl", lifespan: "2w", size: 0 }] },
    { id: 3, kind: "graveyard-quota", project: "D:\\work", createdAt: "", fingerprint: "fp3", candidates: [{ path: "D:\\work\\big.bin", lifespan: "quota", size: 999 }] },
    { id: 4, kind: "container", project: "D:\\work", createdAt: "", fingerprint: "fp4", blocked: "docker-unavailable", candidates: [{ path: "docker:web", lifespan: "3d", size: 0 }] },
  ];
  const eligible = batchableProposals(proposals);
  assert.deepEqual(eligible.map((p) => p.id), [1, 2]);
  assert.equal(proposalDisplayTarget(proposals[0]), "D:\\dl\\old");
  assert.equal(proposalDisplayTarget(proposals[1]), "D:\\dl");
});

test("aggregate watch-burial targets use the policy root and partial receipts keep every result", () => {
  const aggregate: Proposal = {
    id: 9, kind: "watch-burial", project: "D:\\fallback", createdAt: "", fingerprint: "aggregate",
    watchId: 3, watchBurial: { policyPath: "D:\\Downloads" },
    candidates: [{ path: "D:\\Downloads\\a", lifespan: "expired", size: 10 }, { path: "D:\\Downloads\\b", lifespan: "expired", size: 20 }],
  };
  assert.equal(proposalDisplayTarget(aggregate), "D:\\Downloads");
  assert.equal(proposalDisplayTarget({ ...aggregate, watchBurial: undefined }), "D:\\fallback");
  assert.equal(proposalDisplayTarget({ ...aggregate, watchBurial: undefined, project: "" }), "D:\\Downloads\\a");
  assert.equal(proposalDisplayTarget({ ...aggregate, candidates: aggregate.candidates.slice(0, 1) }), "D:\\Downloads\\a");
  const receipt = approvalReceipt({ results: [{ ref: "#9", remaining: ["D:\\Downloads\\b"], results: [{ ref: "D:\\Downloads\\a", action: "buried" }, { ref: "D:\\Downloads\\b", error: "locked" }] }] }, "no reply");
  assert.equal(receipt.partial, true);
  assert.deepEqual(receipt.rows, [{ ref: "D:\\Downloads\\a", error: undefined, pending: false }, { ref: "D:\\Downloads\\b", error: "locked", pending: true }]);
});

test("formatFailureSummary and batchApprovalDetails keep partial failures concise and complete", () => {
  assert.equal(
    formatFailureSummary([
      { ref: "#10", error: "changed" },
      { ref: "#11", error: "protected" },
      { ref: "#12", error: "locked" },
    ], "; "),
    "#10 changed; #11 protected; …",
  );
  const details = batchApprovalDetails(
    {
      approvedCount: 1,
      buriedCount: 1,
      failedCount: 2,
      failures: [{ ref: "#2", error: "changed" }, { ref: "#3", error: "a: denied" }],
      results: [
        { ref: "#1", results: [{ ref: "D:\\dl\\ok", action: "buried" }] },
        { ref: "#2", error: "changed", errorCode: "proposal_changed" },
        { ref: "#3", remaining: ["a"], results: [{ ref: "ok", action: "added" }, { ref: "a", error: "denied" }] },
      ],
    },
    "Applied",
    (r) => `Pending: ${r}`,
    (r) => `Failed: ${r}`,
  );
  assert.deepEqual(details, [
    ["#2", "changed"],
    ["#3: ok", "Applied"],
    ["#3: a", "Pending: denied"],
  ]);
});

test("aggregateBatchQuotaEviction sums purged/freed/failed counts and keeps final afterBytes", () => {
  assert.equal(aggregateBatchQuotaEviction([{ ref: "#1" }, { ref: "#2", quotaEviction: { maxBytes: 500, beforeBytes: 400, afterBytes: 400, freedBytes: 0, purgedCount: 0 } }]), undefined);
  assert.deepEqual(
    aggregateBatchQuotaEviction([
      { ref: "#1", quotaEviction: { maxBytes: 500, beforeBytes: 650, afterBytes: 480, freedBytes: 170, purgedCount: 2, failedCount: 0 } },
      { ref: "#2" },
      { ref: "#3", quotaEviction: { maxBytes: 500, beforeBytes: 590, afterBytes: 430, freedBytes: 160, purgedCount: 1, failedCount: 1 } },
    ]),
    { maxBytes: 500, beforeBytes: 650, afterBytes: 430, freedBytes: 330, purgedCount: 3, failedCount: 1 },
  );
});

test("summarizeBatchApprovalSnapshot counts aggregated watch-burial entries accurately", () => {
  const snapshot: Proposal[] = [
    {
      id: 1, kind: "watch-burial", project: "", createdAt: "", fingerprint: "fp1",
      watchBurial: { policyPath: "D:\\dl", entries: [
        { itemId: 10, itemRev: 1, path: "D:\\dl\\a", isDir: true, files: 2, size: 100 },
        { itemId: 11, itemRev: 1, path: "D:\\dl\\b", isDir: true, files: 3, size: 200 },
        { itemId: 12, itemRev: 1, path: "D:\\dl\\c", isDir: true, files: 1, size: 50 },
      ] },
      candidates: [
        { path: "D:\\dl\\a", lifespan: "expired", size: 100 },
        { path: "D:\\dl\\b", lifespan: "expired", size: 200 },
        { path: "D:\\dl\\c", lifespan: "expired", size: 50 },
      ],
    },
    { id: 2, kind: "watch-burial", project: "", createdAt: "", fingerprint: "fp2", candidates: [{ path: "D:\\other\\x", lifespan: "expired", size: 10 }] },
    { id: 3, kind: "watch-policy", project: "D:\\work", createdAt: "", fingerprint: "fp3", candidates: [{ path: "D:\\work", lifespan: "7d", size: 0 }] },
  ];
  assert.deepEqual(summarizeBatchApprovalSnapshot(snapshot), {
    burialProposalCount: 2,
    burialItemCount: 4,
    otherProposalCount: 1,
  });
  assert.equal(watchBurialAllDirs(snapshot[0]), true);
  assert.equal(watchBurialAllDirs(snapshot[1]), true);
  const mixed: Proposal = {
    ...snapshot[0],
    watchBurial: {
      policyPath: "/tmp/dl",
      entries: [
        { itemId: 10, itemRev: 1, path: "/tmp/dl/a", isDir: true, files: 2, size: 100 },
        { itemId: 11, itemRev: 1, path: "/tmp/dl/b.zip", isDir: false, files: 1, size: 200 },
      ],
    },
  };
  assert.equal(watchBurialAllDirs(mixed), false);
  assert.equal(countBuriedResults({ ref: "#1", results: [{ ref: "a", action: "buried" }, { ref: "b", action: "refused", error: "git" }, { ref: "c", action: "buried" }] }, 3), 2);
  assert.equal(countBuriedResults({ ref: "#1" }, 3), 3);

  const emptyOnly: Proposal = {
    ...snapshot[0],
    watchBurial: {
      policyPath: "D:\\dl",
      entries: [
        { itemId: 20, itemRev: 1, path: "D:\\dl\\e1", isDir: true, emptyDir: true, files: 0, size: 0 },
        { itemId: 21, itemRev: 1, path: "D:\\dl\\e2", isDir: true, emptyDir: true, files: 0, size: 0 },
      ],
    },
  };
  assert.deepEqual(summarizeWatchBurialKinds(emptyOnly), { emptyDirs: 2, nonEmptyDirs: 0, files: 0, totalFiles: 0 });
  const emptyAndFiles: Proposal = {
    ...snapshot[0],
    watchBurial: {
      policyPath: "/tmp/dl",
      entries: [
        { itemId: 22, itemRev: 1, path: "/tmp/dl/e1", isDir: true, emptyDir: true, files: 0, size: 0 },
        { itemId: 23, itemRev: 1, path: "/tmp/dl/a.tmp", isDir: false, files: 1, size: 100 },
      ],
    },
  };
  assert.deepEqual(summarizeWatchBurialKinds(emptyAndFiles), { emptyDirs: 1, nonEmptyDirs: 0, files: 1, totalFiles: 1 });
});
