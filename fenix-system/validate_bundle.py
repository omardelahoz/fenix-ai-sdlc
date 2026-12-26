"""Static validator for the proposed Fenix engineering-governance package.
No external dependencies. Does not execute the Fenix engine or quality gates.
"""
from pathlib import Path
import hashlib
import json
import re

ROOT = Path(__file__).resolve().parent
POLICY_ROOT = (ROOT / "policies").resolve()

def require(condition, message):
    if not condition:
        raise ValueError(message)

def unique_pairs(pairs):
    obj = {}
    for key, value in pairs:
        require(key not in obj, f"Duplicate JSON key: {key}")
        obj[key] = value
    return obj

def main():
    data = json.loads((ROOT / "policy-manifest.json").read_text(encoding="utf-8"),
                      object_pairs_hook=unique_pairs)
    require(data["schemaVersion"] == 1, "Unsupported proposed schemaVersion")
    require(data["integrity"]["algorithm"] == "SHA-256", "Unexpected digest algorithm")
    catalog, controls = {}, set()
    for entry in data["policies"]:
        key = entry["id"], entry["version"]
        require(key not in catalog, f"Duplicate policy version: {key}")
        require(re.fullmatch(r"[a-z0-9-]+", entry["id"]), f"Invalid policy ID: {key}")
        rel = Path(entry["path"])
        require(not rel.is_absolute() and ".." not in rel.parts, f"Unsafe path: {rel}")
        path = (ROOT / rel).resolve()
        require(path.is_relative_to(POLICY_ROOT) and path.is_file(), f"Missing/unsafe policy: {rel}")
        require(not (ROOT / rel).is_symlink(), f"Symlink not allowed: {rel}")
        require(path.name == entry["id"] + ".md", f"Policy filename mismatch: {rel}")
        raw = path.read_bytes().replace(b"\r\n", b"\n")
        actual = hashlib.sha256(raw).hexdigest()
        require(actual == entry["sha256"], f"Policy hash mismatch: {key}")
        text = raw.decode("utf-8")
        require(f"Policy ID: {key[0]}  " in text, f"Policy ID mismatch: {key}")
        require(f"Version: {key[1]}  " in text, f"Policy version mismatch: {key}")
        ids = re.findall(r"^### ([A-Z]+-\d{2}) - ", text, re.M)
        require(ids, f"No controls in {key}")
        for control in ids:
            require(control not in controls, f"Duplicate control ID: {control}")
            controls.add(control)
        catalog[key] = entry
    require({e["path"] for e in catalog.values()} == {p.relative_to(ROOT).as_posix() for p in POLICY_ROOT.glob("*.md")}, "Uncataloged policy files")
    require(len(catalog) == 17, "Expected 17 policy entries in this bundle")
    require(set(data["bindings"]) == {p.name for p in (ROOT / "agents").iterdir() if p.is_dir()}, "Agent binding set mismatch")
    require(len(data["bindings"]) == 9, "Expected 9 agent bindings")
    for agent_id, binding in data["bindings"].items():
        require(re.fullmatch(r"[a-z0-9-]+", agent_id), f"Invalid agent ID: {agent_id}")
        agent_path = ROOT / "agents" / agent_id / "agent.md"
        require(agent_path.is_file(), f"Missing agent: {agent_id}")
        text = agent_path.read_text(encoding="utf-8")
        require(re.search(r"^version: " + re.escape(binding["agentVersion"]) + r"$", text, re.M), "Agent version mismatch")
        require(all((agent_path.parent / name).is_file() for name in ("agent.md","behavior.md","skills.md","validators.md","checklist.md","examples.md")), f"Missing companion file: {agent_id}")
        keys = [(e["id"], e["version"]) for e in binding["requiredPolicies"]]
        require(len(keys) == len(set(keys)), f"Duplicate binding: {agent_id}")
        require(len({k[0] for k in keys}) == len(keys), f"Conflicting policy versions: {agent_id}")
        for key in keys:
            require(key in catalog, f"Unknown policy binding: {key}")
            path = catalog[key]["path"]
            require(f"(../../{path})" in text, f"Missing agent Markdown reference: {path}")
        print(f"{agent_id}: {len(keys)} required policy references validated")
    print(f"OK: {len(catalog)} policies, {len(controls)} unique controls, intact content hashes.")
    print("Static package validation only; actual Fenix integration remains unverified.")

if __name__ == "__main__":
    main()
