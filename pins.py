"""Regenerate the reviewed package manifest from a local WCS2 checkout."""
import ast
import json
from pathlib import Path
import sys

def value(node):
    if isinstance(node, ast.BinOp) and isinstance(node.op, ast.Add):
        return value(node.left) + value(node.right)
    if isinstance(node, ast.Name):
        return constants[node.id]
    if isinstance(node, ast.Tuple):
        return tuple(map(value, node.elts))
    if isinstance(node, ast.Dict):
        return {value(k): value(v) for k,v in zip(node.keys, node.values)}
    return ast.literal_eval(node)

constants = {}
for stmt in ast.parse(Path(sys.argv[1]).read_text(encoding="utf-8")).body:
    if isinstance(stmt, ast.Assign) and isinstance(stmt.targets[0], ast.Name):
        name = stmt.targets[0].id
        if name in ("CSS", "GH", "PACKAGES"):
            constants[name] = value(stmt.value)
packages = list(constants["PACKAGES"].items())[1:]
result = []
for key, (name, (url, digest, prefix)) in zip(
    ["CounterStrikeSharp ", "CS2MenuManager ", "MultiAddonManager ", "WCS2 "], packages, strict=True
):
    if not name.startswith(key) or not url.startswith("https://github.com/") or len(bytes.fromhex(digest)) != 32:
        raise ValueError(name)
    result.append(dict(name=name,url=url,sha=digest,prefix=prefix))
Path("packages.json").write_text(json.dumps(result,indent=2)+"\n", encoding="utf-8")
