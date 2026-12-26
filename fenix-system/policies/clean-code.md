# Clean Code

Policy ID: clean-code  
Version: 1.0.0  
Applicability: all engineering contributors.

## Normative controls

MUST controls apply whenever relevant to the assigned responsibility and approved task. A truly irrelevant control may be N/A with a reason. Missing applicable mandatory evidence is not a pass; follow QG. Project-specific decisions and approved architecture govern implementation details. Escalate conflicts; do not silently weaken requirements.

### CC-01 - Intent and naming

**Requirement:** Use descriptive domain terminology, meaningful function and variable names, and existing language conventions. Name behavior rather than implementation trivia. Replace unexplained magic values with approved domain constants or configuration.

**Evidence:** Diff review shows intent-revealing names and domain glossary consistency.

### CC-02 - Cohesion and clarity

**Requirement:** Keep functions cohesive and control flow understandable. Prefer early validation and explicit outcomes. Separate unrelated responsibilities according to architecture; do not split functions solely to game complexity.

**Evidence:** Review the affected functions and actual complexity evidence where mandated by QG.

### CC-03 - Errors and side effects

**Requirement:** Make side effects and failure behavior explicit. Never silently swallow exceptions, hide failures, fabricate defaults or expose sensitive internals. Follow ERR.

**Evidence:** Negative tests and review of error paths.

### CC-04 - Comments and maintenance

**Requirement:** Document why, constraints, contracts and non-obvious decisions. Remove new dead code and obsolete comments within scope; preserve public docs and tests. Avoid commentary that merely repeats code.

**Evidence:** Diff and documentation review.

### CC-05 - Local, proportionate improvement

**Requirement:** Preserve existing user edits and behavior. Do not reformat unrelated files or attempt broad refactors without approval. Record systemic debt separately.

**Evidence:** Diff against approved scope and regression evidence.

## Review and enforcement

Check applicable controls throughout planning, implementation and review. Record control ID, applicability, outcome and evidence reference. The orchestrator must enforce applicable mandatory gates using real validators; descriptive text alone is not enforcement.
