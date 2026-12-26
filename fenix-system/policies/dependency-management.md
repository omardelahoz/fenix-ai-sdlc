# Dependency Management

Policy ID: dependency-management  
Version: 1.0.0  
Applicability: engineering and review contributors.

## Normative controls

MUST controls apply whenever relevant to the assigned responsibility and approved task. A truly irrelevant control may be N/A with a reason. Missing applicable mandatory evidence is not a pass; follow QG. Project-specific decisions and approved architecture govern implementation details. Escalate conflicts; do not silently weaken requirements.

### DEP-01 - Approved sources and versions

**Requirement:** Use project-declared package manager, manifests, lockfiles and authorized registries. Follow runtime/version compatibility. Do not install arbitrary code, globally alter environment or bypass trust checks.

**Evidence:** Dependency diff, source and version evidence.

### DEP-02 - Minimize dependencies

**Requirement:** Reuse built-in or established solutions where appropriate. Justify new/updated dependencies, assess licensing, maintenance, security and compatibility; obtain approval when required.

**Evidence:** Why needed, alternatives and approval/reference.

### DEP-03 - Vulnerability checks

**Requirement:** Use configured dependency/SCA/security tooling at required scope. Record actual results and severity. Do not suppress vulnerabilities or claim a scan passed without execution.

**Evidence:** Scan command/report; blocking findings routed under QG.

### DEP-04 - Reproducibility and integrity

**Requirement:** Preserve lockfile consistency and checksums where supported. Use canonical install/build workflows. Do not modify unrelated versions or use unpinned sources in violation of project policy.

**Evidence:** Manifest/lockfile diff and reproducible build evidence.

### DEP-05 - Secrets and execution

**Requirement:** Do not expose registry credentials, run unapproved install scripts or access unrelated external networks. Respect authorized sandbox and tool limitations.

**Evidence:** Sanitized logs or explicit blocker.

## Review and enforcement

Check applicable controls throughout planning, implementation and review. Record control ID, applicability, outcome and evidence reference. The orchestrator must enforce applicable mandatory gates using real validators; descriptive text alone is not enforcement.
