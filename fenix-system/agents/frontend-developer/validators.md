---
validators:
  before:
    - UIUXSpecValidator
    - APIContractValidator
  during:
    - BuildValidator
    - ComponentTestValidator
  after:
    - AccessibilityValidator
    - XSSSecurityValidator
    - ResponsiveLayoutValidator
---
