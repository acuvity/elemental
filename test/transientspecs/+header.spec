# Model
model:
  rest_name: header
  resource_name: headers
  entity_name: Header
  package: transient
  group: core
  description: A detached header.
  detached: true

# Attributes
attributes:
  v1:
  - name: name
    description: The name of the header.
    type: string
    exposed: true
    stored: true
    required: true
    example_value: Authorization

  - name: value
    description: The secret value of the header.
    type: string
    exposed: true
    stored: true
    required: true
    secret: true
    transient: true
    example_value: Bearer x
