package buckle

// targetSchema is the JSON Schema of a target's spec.
const targetSchema = `{
  "type": "object",
  "properties": {
    "url": {"type": "string", "minLength": 1, "description": "The controller's address, such as https://192.168.1.1."},
    "api_key": {"type": "string", "minLength": 1, "description": "An API key of the controller, from a Buckle secret."},
    "site": {"type": "string", "description": "The site's name or internal reference. Default: default."},
    "insecure_skip_tls_verify": {"type": "boolean", "description": "Accept any certificate of the controller."},
    "ca_file": {"type": "string", "description": "A PEM file with the controller's certificate authority, where the plugin runs."}
  },
  "required": ["url", "api_key"],
  "additionalProperties": false
}`

// unitSchema is the JSON Schema of a unit's spec.
const unitSchema = `{
  "type": "object",
  "properties": {
    "resources": {
      "type": "array",
      "minItems": 1,
      "description": "The unit's objects, applied in this order and removed in the reverse one.",
      "items": {
        "oneOf": [
          {"type": "string", "minLength": 1, "description": "A file beside unit.yaml with unifi-cli manifests."},
          {
            "type": "object",
            "description": "A unifi-cli manifest.",
            "properties": {
              "apiVersion": {"type": "string"},
              "kind": {"enum": ["Network", "WifiBroadcast", "PortProfile"]},
              "metadata": {
                "type": "object",
                "properties": {"name": {"type": "string", "minLength": 1}},
                "required": ["name"]
              },
              "spec": {"type": "object"}
            },
            "required": ["kind", "metadata", "spec"],
            "additionalProperties": false
          }
        ]
      }
    }
  },
  "required": ["resources"],
  "additionalProperties": false
}`
