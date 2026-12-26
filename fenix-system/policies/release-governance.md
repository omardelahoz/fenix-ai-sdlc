# Release and Deployment Governance

Policy ID: release-governance  
Version: 1.0.0  
Applicability: DevOps, architecture, QA and independent review contributors.

## Normative controls

Apply each relevant MUST control; record applicability, actual evidence and outcome using QG-06. Do not treat an absent required check as a pass. Escalate conflicting approved requirements.

### REL-01 - Approved inputs and immutable revision

**Requirement:** Require approved review/test evidence tied to release candidate and actual commit/artifact; verify provenance and release scope. Do not interpret a review recommendation as approval.

**Evidence:** Candidate revision, approval evidence and artifact digests.

### REL-02 - Reproducible packaging

**Requirement:** Use approved runtime/build scripts, pinned sources/lockfiles and least-privilege runtime. Build and test in authorized environment; report actual commands/digests. No unsupported deployment claims.

**Evidence:** Build evidence, artifact manifest, dependencies and configuration inventory.

### REL-03 - Secrets and configuration

**Requirement:** Use approved secret injection/scoped identities. Document configuration names, required values/types without actual secrets, and target constraints. Harden containers if used; do not expose private data.

**Evidence:** Secret scan evidence, safe templates, configuration review.

### REL-04 - Health and release verification

**Requirement:** Use approved readiness/liveness/smoke tests, monitoring, success/abort thresholds, ownership and staged promotion when required. Verify checks on authorized environment; missing target context blocks deployment readiness.

**Evidence:** Executed smoke/health evidence, monitoring and go/no-go criteria.

### REL-05 - Rollback and migration safety

**Requirement:** Specify versioned recovery procedure, trigger, order, data/schema compatibility, coordinated backup/restore or forward recovery, validation, owner and limitations. An image downgrade alone is not sufficient for incompatible data changes.

**Evidence:** Rollback/runbook review and actual rehearsal where required.

### REL-06 - Promotion and release documentation

**Requirement:** Provide release notes, scope, risks, runbook, operational changes and required approval. Packaging is not deployment; never deploy/merge/push/publish or mutate shared environment without explicit separate authority.

**Evidence:** ReleasePackage, DeploymentRunbook, ReleaseNotes, applicable RollbackPlan and gate evidence.

