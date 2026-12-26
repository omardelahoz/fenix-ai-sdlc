---
validators:
  before:
    - CodeReviewApprovalValidator
  during:
    - SecretsLeakValidator
    - HealthCheckValidator
  after:
    - RollbackPlanValidator
    - ReleaseNotesValidator
---
