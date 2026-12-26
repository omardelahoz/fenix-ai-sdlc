# UX, Design System and Accessibility

Policy ID: ux-accessibility  
Version: 1.0.0  
Applicability: designers, client implementers, QA and reviewers.

## Normative controls

Apply each relevant MUST control; record applicability, actual evidence and outcome using QG-06. Do not treat an absent required check as a pass. Escalate conflicting approved requirements.

### UX-01 - User-centered interaction

**Requirement:** Design around actual persona, goals, approved permissions and user journeys. Use meaningful labels, visible next actions and feedback; avoid exposing implementation jargon or redundant filler.

**Evidence:** Flow/spec to requirements mapping; inspect affordances.

### UX-02 - Design system and consistency

**Requirement:** Reuse approved tokens, typography, spacing, component variants and platform conventions. Document new tokens and component ownership; do not copy proprietary interfaces or introduce unrelated visual redesign.

**Evidence:** Design token/component references and visual review.

### UX-03 - Responsive and platform-aware layout

**Requirement:** Define realistic viewport/resizable behavior, overflow, content hierarchy, localization and long text. Use target-platform idioms; do not mix XAML dialects or assume browser APIs.

**Evidence:** Validated representative screen sizes and target platform.

### UX-04 - Accessible interaction

**Requirement:** Apply project-approved accessibility target, e.g. WCAG AA where configured; evaluate contrast, keyboard/focus order, visible focus, names/roles, screen reader behavior, reduced motion, errors and non-color cues. Native apps use relevant platform accessibility APIs.

**Evidence:** Actual accessibility checks/inspection and explicit limitations; no certification claim.

### UX-05 - States and recovery

**Requirement:** Define populated, loading, empty and error states plus success, disabled, permission-denied, offline and validation states where relevant. Preserve entered data when permitted; indicate retry and safe recovery consistent with contracts.

**Evidence:** State/action matrix and relevant interaction tests.

### UX-06 - Safe UI and content

**Requirement:** No hardcoded secrets/client authorization assumptions. Minimize sensitive content; specify confirmation for risky actions and use approved API/authorization behavior. Apply SEC/API where applicable.

**Evidence:** Sensitive-field review and UI negative/permission cases.

### UX-07 - Handoff and verification

**Requirement:** Provide screen specifications, data-binding points, component contracts and actions. For generated markup use exact target technology; distinguish mock/prototype from implemented behavior. Verify markup/preview when tools exist and disclose not-run checks.

**Evidence:** Artifacts, actual preview or syntax evidence, traceability and limitations.

