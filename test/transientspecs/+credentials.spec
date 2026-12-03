# Model
model:
  rest_name: credentials
  resource_name: credentials
  entity_name: Credentials
  package: transient
  group: core
  description: Detached credentials.
  detached: true

# Attributes
attributes:
  v1:
  - name: token
    description: A secret token.
    type: string
    exposed: true
    stored: true
    required: true
    secret: true
    transient: true
    max_length: 8
    example_value: token
