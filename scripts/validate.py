"""Lint OpenAPI and check each published example against the request schema."""
import json
from pathlib import Path

import yaml
from jsonschema import Draft202012Validator
from openapi_spec_validator import validate

root = Path(__file__).resolve().parents[1]
spec = yaml.safe_load((root / "openapi.yaml").read_text(encoding="utf-8"))
validate(spec)
operation = spec["paths"]["/api/v1/heartbeat"]["post"]
ack = operation["responses"]["200"]["content"]["application/json"]
ack_schema = Draft202012Validator(ack["schema"])
ack_schema.validate(ack["example"])
if ack["example"] != {} or ack_schema.is_valid({"unexpected": True}):
    raise SystemExit("Expected the empty JSON acknowledgment object")
media = operation["requestBody"]["content"]["application/json"]
schema = {"components": spec["components"], **media["schema"]}
Draft202012Validator.check_schema(schema)
validator = Draft202012Validator(schema)
fixtures = {
    "heartbeat.json": True,
    "bad-key.json": True,  # This fails authentication, not schema validation.
    "invalid-interval.json": False,
}
if media["examples"]["local"]["externalValue"] != "./examples/heartbeat.json":
    raise SystemExit("Missing or incorrect mock example link")
if set(fixtures) != {p.name for p in (root / "examples").glob("*.json")}:
    raise SystemExit("List each fixture and its expected schema result")
for name, valid in fixtures.items():
    data = json.loads((root / "examples" / name).read_text(encoding="utf-8"))
    errors = list(validator.iter_errors(data))
    if valid and errors:
        raise errors[0]
    if not valid and [list(e.path) for e in errors] != [["heartbeat_interval_seconds"]]:
        raise SystemExit(f"{name} must fail only the interval constraint")
    print(f"{name} matches expected schema result")
