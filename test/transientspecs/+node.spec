# Model
model:
  rest_name: node
  resource_name: nodes
  entity_name: Node
  package: transient
  group: core
  description: A recursive detached node with a transient secret.
  detached: true

# Attributes
attributes:
  v1:
  - name: child
    description: The child node.
    type: ref
    exposed: true
    subtype: node
    extensions:
      noInit: true
      refMode: pointer

  - name: secret
    description: A transient secret.
    type: string
    exposed: true
    transient: true
    required: true
    example_value: secret
