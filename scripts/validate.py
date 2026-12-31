"""Lint OpenAPI and check each published example against the request schema."""
import json
from pathlib import Path

import yaml
from jsonschema import Draft202012Validator
from openapi_spec_validator import validate

root = Path(__file__).resolve().parents[1]
spec = yaml.safe_load((root / "openapi.yaml").read_text(encoding="utf-8"))
validate(spec)
if [server["url"] for server in spec["servers"]] != [
    "https://admin.example.com", "http://127.0.0.1:8080"
]:
    raise SystemExit("Keep HTTPS first and include the local HTTP mock example")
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
expected.update({"performance.json", "inventory.json", "inventory-reference.json", "shutdown.json"})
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
    {"capabilities": {"performance": True, "inventory": True, "shutdown": True}},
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

def optional_sample(name, feature):
    link = name.replace("-", "_")
    if media["examples"][link]["externalValue"] != f"./examples/{name}.json":
        raise SystemExit(f"Incorrect {name} example link")
    raw = (examples / f"{name}.json").read_bytes()
    sample = json.loads(raw.decode("utf-8"), object_pairs_hook=unique_fields,
                        parse_constant=invalid_constant, parse_float=invalid_constant)
    validator.validate(sample)
    if (len(raw) > 8192 or sample["instance_id"] == sample["auth"]["client_id"]
            or sample["status"]["player_count"] > sample["server"]["max_players"]
            or set(sample["extensions"]) != {feature}):
        raise SystemExit(f"Invalid {name} fixture")
    for invalid in [
        {**current, "capabilities": sample["capabilities"]},
        {**sample, "extensions": {}},
        {**sample, "capabilities": ["reports_status"]},
        {**sample, "capabilities": ["reports_" + feature]},
    ]:
        if validator.is_valid(invalid):
            raise SystemExit(f"Invalid {name} capability pairing accepted")
    print(f"{name}.json and capability pairing validated")
    return sample


def reject(feature, sample, payloads):
    for payload in [None, {}, [], *payloads]:
        if validator.is_valid({**sample, "extensions": {feature: payload}}):
            raise SystemExit(f"Invalid {feature} object accepted")


sample = optional_sample("performance", "performance")
if sample["extensions"]["performance"]["server_fps"] != 42:
    raise SystemExit("Invalid performance fixture")
for n in [0, 1000, 1001, 5234, 2147483647]:
    validator.validate({
        **sample,
        "capabilities": ["reports_performance", "reports_status", "example_future"],
        "extensions": {"performance": {"server_fps": n}, "example_future": {}},
    })
reject("performance", sample, [
    {"Server_FPS": 1}, {"server_fps": 1, "extra": True},
    *({"server_fps": value} for value in [-1, 2147483648, 12.5, True, None, "42"]),
])

full = optional_sample("inventory", "inventory")
ref = optional_sample("inventory-reference", "inventory")
shutdown = optional_sample("shutdown", "shutdown")
revision = full["extensions"]["inventory"]["revision"]
if (revision != full["sequence_number"] or not full["extensions"]["inventory"].get("mods")
        or ref["extensions"]["inventory"] != {"revision": revision}
        or ref["instance_id"] != full["instance_id"] or revision >= ref["sequence_number"]):
    raise SystemExit("Inventory fixtures must share a revision and run")
reject("inventory", full, [
    {"mods": []}, {"revision": 1, "extra": True},
    *({"revision": v} for v in [0, 2147483648, 1.5, "1", True, None]),
    *({"revision": 1, "mods": v} for v in [
        None, {}, "one", [None], [1], [""], ["x", "x"], ["x" * 65], ["x "], [" x"],
        ["x\n"], ["x/y"], ["x:y"], ["é"], ["_x"], [str(i) for i in range(33)],
    ]),
])
reject("shutdown", shutdown, [
    {"mission_finish": True, "extra": 1},
    *({"mission_finish": v} for v in [False, None, 1, "true", []]),
])
for names in [[], ["x" * 64], [str(i) for i in range(32)]]:
    validator.validate({
        **shutdown,
        "capabilities": ["reports_status", "reports_performance", "reports_inventory", "reports_shutdown"],
        "extensions": {**sample["extensions"], **shutdown["extensions"],
                       "inventory": {"revision": 1, "mods": names}},
    })
print("Optional extension constraints validated")
