---
validators:
  before:
    - AcceptanceCriteriaValidator
  during:
    - TestExecutionValidator
    - CoverageThresholdValidator
  after:
    - TraceabilityMatrixValidator
    - DefectSeverityValidator
---
