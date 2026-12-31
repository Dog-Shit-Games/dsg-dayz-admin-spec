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

def unique_fields(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("duplicate JSON property")
        result[key] = value
    return result


def invalid_constant(_):
    raise ValueError("expected a JSON number")


examples = root / "examples"
fixtures = {"heartbeat.json", "bad-key.json", "invalid-interval.json"}
shapes = [
    ("local", "", "Report", ["status", "heartbeat_interval_seconds"]),
    ("legacy", "legacy/", "LegacyReport", ["heartbeat_interval_seconds"]),
]
expected = {prefix + name for _, prefix, _, _ in shapes for name in fixtures}
expected.add("performance.json")
if expected != {p.relative_to(examples).as_posix() for p in examples.rglob("*.json")}:
    raise SystemExit("List each fixture and its expected schema result")

for link, prefix, shape, interval_path in shapes:
    if media["examples"][link]["externalValue"] != f"./examples/{prefix}heartbeat.json":
        raise SystemExit(f"Incorrect {link} example link")
    branch = Draft202012Validator({
        "components": spec["components"],
        "$ref": f"#/components/schemas/{shape}",
    })
    for name in sorted(fixtures):
        path = examples / prefix / name
        raw = path.read_bytes()
        if len(raw) > 8192:
            raise SystemExit(f"{path} exceeds the wire limit")
        data = json.loads(
            raw.decode("utf-8"),
            object_pairs_hook=unique_fields,
            parse_constant=invalid_constant,
        )
        # A well-formed wrong key passes schema validation. Authentication
        # belongs to the receiver. Check the invalid fixture's specific error.
        valid = name != "invalid-interval.json"
        if validator.is_valid(data) != valid:
            raise SystemExit(f"Unexpected oneOf result for {path}")
        errors = list(branch.iter_errors(data))
        if valid and errors:
            raise errors[0]
        if not valid and [(list(e.path), e.validator) for e in errors] != [
            (interval_path, "minimum")
        ]:
            raise SystemExit(f"{path} must fail only the interval minimum")
        if data.get("instance_id") == data["auth"]["client_id"]:
            raise SystemExit(f"{path} uses the registration ID as the run ID")
        status = data.get("status", data)
        server = data.get("server", data)
        if status["player_count"] > server["max_players"]:
            raise SystemExit(f"{path} exceeds the reported capacity")
        print(f"{prefix}{name} matches expected schema result")

# JSON Schema cannot reject duplicate names after parsing. Go tests cover
# the byte-level rules, including duplicates in ignored nested objects.
current = json.loads((examples / "heartbeat.json").read_text(encoding="utf-8"))
for overrides in [
    {"server_name": "legacy"},
    {"capabilities": ["example_future"]},
    {"capabilities": ["reports_status", "reports_status"]},
    {"sequence_number": 0},
    {"extensions": {"Invalid": {}}},
    {"extensions": {"example_future": []}},
]:
    if validator.is_valid({**current, **overrides}):
        raise SystemExit(f"Invalid {next(iter(overrides))} accepted by the schema")
validator.validate({
    **current,
    "capabilities": ["reports_status", "example_future"],
    "extensions": {"example_future": {"nested": [None, {}]}},
})

if media["examples"]["performance"]["externalValue"] != "./examples/performance.json":
    raise SystemExit("Incorrect performance example link")
raw = (examples / "performance.json").read_bytes()
sample = json.loads(raw.decode("utf-8"), object_pairs_hook=unique_fields,
                    parse_constant=invalid_constant, parse_float=invalid_constant)
validator.validate(sample)
if (len(raw) > 8192 or sample["instance_id"] == sample["auth"]["client_id"]
        or sample["status"]["player_count"] > sample["server"]["max_players"]
        or sample["extensions"]["performance"]["server_fps"] != 42):
    raise SystemExit("Invalid performance fixture")
for n in [0, 1000]:
    validator.validate({
        **sample,
        "capabilities": ["reports_performance", "reports_status", "example_future"],
        "extensions": {"performance": {"server_fps": n}, "example_future": {}},
    })
for invalid in [
    {**current, "capabilities": sample["capabilities"]},
    {**sample, "extensions": {}},
    {**sample, "capabilities": ["reports_status"]},
    {**sample, "capabilities": ["reports_performance"]},
]:
    if validator.is_valid(invalid):
        raise SystemExit("Invalid performance capability pairing accepted")
for payload in [
    None, {}, [], {"Server_FPS": 1}, {"server_fps": 1, "extra": True},
    *({"server_fps": value} for value in [-1, 1001, 12.5, True, None, "42"]),
]:
    if validator.is_valid({**sample, "extensions": {"performance": payload}}):
        raise SystemExit("Invalid performance object accepted")
print("performance.json and opt-in schema constraints validated")
