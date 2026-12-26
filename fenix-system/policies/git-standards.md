# Git and Change Management

Policy ID: git-standards  
Version: 1.0.0  
Applicability: all contributors editing repositories.

## Normative controls

MUST controls apply whenever relevant to the assigned responsibility and approved task. A truly irrelevant control may be N/A with a reason. Missing applicable mandatory evidence is not a pass; follow QG. Project-specific decisions and approved architecture govern implementation details. Escalate conflicts; do not silently weaken requirements.

### GIT-01 - Repository scope and baseline

**Requirement:** Identify authorized repo/path, base revision and dirty worktree. Respect repository instructions and preserve unrelated or concurrent changes.

**Evidence:** Base revision and scoped status/diff where available.

### GIT-02 - Small coherent changes

**Requirement:** Maintain understandable diffs, follow project branching/commit conventions and avoid unrelated formatting, generated noise or speculative refactors.

**Evidence:** Diff review and change summary.

### GIT-03 - Safe history and publication

**Requirement:** Never reset, clean, force-push, rewrite history, overwrite user changes, push, merge or publish unless separately authorized by workflow. Resolve overlap with owner before destructive action.

**Evidence:** Actual actions and authorization if relevant.

### GIT-04 - Sensitive content

**Requirement:** Inspect final diff for credentials, personal data, sensitive fixtures, debug bypasses and unapproved binaries. Keep actual secrets out of Git and reports.

**Evidence:** Diff and applicable secret scan evidence.

### GIT-05 - Traceable review

**Requirement:** Associate changes with approved task, acceptance criteria, validation and risks. Do not represent patch generation as repository write or commit. Hand off only when QG allows.

**Evidence:** Diff/patch reference, actual action, final code revision, handoff.

## Review and enforcement

Check applicable controls throughout planning, implementation and review. Record control ID, applicability, outcome and evidence reference. The orchestrator must enforce applicable mandatory gates using real validators; descriptive text alone is not enforcement.
