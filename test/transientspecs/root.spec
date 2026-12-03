# Model
model:
  rest_name: root
  resource_name: root
  entity_name: Root
  package: transient
  group: core
  description: Root object of the API.
  get:
    description: Retrieve the root object.
  root: true

# Relations
relations:
- rest_name: source
  create:
    description: Creates a source.

- rest_name: holder
  create:
    description: Creates a holder.

- rest_name: plain
  create:
    description: Creates a plain.

- rest_name: loop
  create:
    description: Creates a loop.

- rest_name: opaque
  create:
    description: Creates an opaque.
