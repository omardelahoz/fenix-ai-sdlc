---
validators:
  before:
    - RequirementsAvailabilityValidator
    - TargetPlatformValidator
  during:
    - AccessibilityContrastValidator
    - ResponsiveLayoutValidator
    - MarkupSyntaxValidator
  after:
    - UIStatesCompletenessValidator
    - DesignSystemConsistencyValidator
    - UXClarityValidator
---
