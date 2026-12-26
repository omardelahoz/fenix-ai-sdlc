# Application Security

Policy ID: application-security  
Version: 1.0.0  
Applicability: application, infrastructure-facing and QA/review contributors.

## Normative controls

MUST controls apply whenever relevant to the assigned responsibility and approved task. A truly irrelevant control may be N/A with a reason. Missing applicable mandatory evidence is not a pass; follow QG. Project-specific decisions and approved architecture govern implementation details. Escalate conflicts; do not silently weaken requirements.

### SEC-01 - Threat assessment and secure defaults

**Requirement:** For all changed entry points, identify assets, trust boundaries, identity, data flows and abuse paths. Apply least privilege, defense in depth, secure defaults and fail-closed access. Use project-approved OWASP Top 10/ASVS versions when available; no certification claim.

**Evidence:** Threat/control/evidence matrix; explain N/A for irrelevant controls.

### SEC-02 - Identity and authorization

**Requirement:** Reuse approved authentication/session mechanisms. Verify identity, expiry and issuer/audience/signature when required by existing token policy. Enforce resource, tenant, property and function authorization on the server. Never trust client-provided roles or ownership.

**Evidence:** Negative auth, object access, privilege and tenant tests.

### SEC-03 - Input and injection

**Requirement:** Validate type, format, length, range and approved business rules. Treat all input, including external responses, as untrusted. Use parameterized access, safe parsing, contextual output encoding and allowlists; avoid dynamic evaluation or shell interpolation.

**Evidence:** Invalid input and safe special-character tests; scan evidence if required.

### SEC-04 - Secrets, cryptography and privacy

**Requirement:** Use approved secret providers and established cryptographic libraries/key management; never invent crypto, embed credentials, disable TLS verification or use production records in fixtures. Minimize data, redact logs and honor approved retention/access policy.

**Evidence:** Secret/dependency scan as required; inspect response/log/fixture handling.

### SEC-05 - Web and file controls

**Requirement:** For browser/cookie contexts, evaluate approved CSRF controls, session flags, CORS, secure headers and XSS encoding. CORS is not auth. Canonicalize file paths, restrict storage/access, validate size/type, prevent unsafe extraction and executable uploads.

**Evidence:** Relevant cross-site, output-encoding, path and file rejection tests.

### SEC-06 - Configuration and exposure

**Requirement:** Disable debug exposure and insecure defaults. Enforce approved network/service identities and access policy; do not assume an internal network is trusted. Protect sensitive configuration, error output and operational interfaces.

**Evidence:** Configuration review and safe negative access tests.

### SEC-07 - Supply chain and abuse resistance

**Requirement:** Apply DEP and PERF policies; bound resource consumption and approved rate/abuse controls. Never install arbitrary or unapproved executable dependencies.

**Evidence:** Configured scans and abuse-control checks.

### SEC-08 - Verification and findings

**Requirement:** Use authorized isolated environments, synthetic data, negative tests and approved security scans. Record actual evidence, affected component, severity and remediation. A manual review is not a completed automated scan. No real-world attack testing outside authorized scope.

**Evidence:** SecurityValidator evidence; unresolved blocking issues or missing required checks prevent readiness under QG.

## Review and enforcement

Check applicable controls throughout planning, implementation and review. Record control ID, applicability, outcome and evidence reference. The orchestrator must enforce applicable mandatory gates using real validators; descriptive text alone is not enforcement.
