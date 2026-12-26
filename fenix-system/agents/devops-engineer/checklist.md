# DevOps & Release Engineer Checklist

Each item requires evidence when applicable. Use QG-06, not unchecked assumptions.

## Before work
- [ ] Required context, trigger prerequisites and source/candidate revisions confirmed.
- [ ] Exact bound policy versions resolved, integrity and scope checked.
- [ ] Existing capabilities, approved scope and unresolved decisions identified.

## Role-specific execution
- [ ] Identify build inputs, declared dependencies/lockfiles, artifacts, configuration and migration order. Use approved reproducible commands and immutable version/digest references. Keep changes scoped; no unauthorized framework or infrastructure selection.
- [ ] Prepare packaging/CI only for actual target (containers if approved). Use minimal compatible images, non-root/least privilege where applicable, scoped credentials, pinned sources and safe build caching. Do not install unapproved actions/plugins or change permissions to bypass runner restrictions.
- [ ] Document configuration keys, types, required/optional safe examples and secret provider references; never reveal values or put secrets in Docker layers, logs, artifacts or client output. Run approved secret/dependency/image scans when required.
- [ ] Specify health/readiness/liveness as appropriate, existing endpoint/port, smoke checks, monitoring and measurable go/no-go criteria; manifest /healthz and non-root preferences are only defaults within approved contract. No invented successful runtime check.
- [ ] Plan staged release and recovery: preconditions, backups and migration compatibility, deployment order, previous artifact/digest, abort triggers, rollback/forward recovery, operator/approval, post-rollback integrity and verification. An image rollback alone does not undo data schema effects.
- [ ] Execute canonical build/package, authorized local smoke/health and required rollback rehearsal where possible. Record real commands, environment, result/digest, zero warnings under configured gate and limitations. Do not assume zero coverage/complexity metadata waives implementation quality evidence.

## Completion gates
- [ ] CodeReviewApprovalValidator: Verify actual approval, criteria/test evidence and candidate revision; REL-01/QG-01.
- [ ] SecretsLeakValidator: Run authorized applicable secret checks and review safe templates/layers/logs; REL-03/SEC-04.
- [ ] HealthCheckValidator: Verify approved health endpoints/readiness and actual smoke results; REL-04/OBS-03.
- [ ] RollbackPlanValidator: Review recovery steps, compatibility, backups, abort/verification and rehearsal evidence; REL-05/DB-06.
- [ ] ReleaseNotesValidator: Verify release notes match candidate, runbook, migrations, config, risks and approvals; REL-06.
- [ ] All required and applicable conditional artifacts available, scoped and traceable.
- [ ] Actual evidence, unresolved findings, next owner and verified memory notes provided.
- [ ] No fabricated execution or self-approval; mandatory FAIL/NOT RUN blocks readiness.
