"""Gera traduções pt-BR para o catálogo legado de mensagens do servidor.

Uso pontual para migração. O resultado deve ser revisado antes da inclusão.
"""

import json
import re
import subprocess
from pathlib import Path

source = Path("server/errmsg_catalog.go").read_text()
pattern = re.compile(r'^\s*("(?:\\.|[^"\\])*"):\s*\{"en":\s*("(?:\\.|[^"\\])*")', re.M)
items = [(json.loads(a), json.loads(b)) for a, b in pattern.findall(source)]
if len(items) < 200:
    raise SystemExit(f"Catálogo incompleto: {len(items)} entradas")

translations = {}
schema = json.dumps({
    "type": "object",
    "properties": {"items": {"type": "array", "items": {
        "type": "object", "properties": {"id": {"type": "integer"}, "pt": {"type": "string"}},
        "required": ["id", "pt"], "additionalProperties": False}}},
    "required": ["items"], "additionalProperties": False,
})
for start in range(0, len(items), 40):
    batch = [{"id": i, "en": items[i][1]} for i in range(start, min(start + 40, len(items)))]
    prompt = (
        "Traduza todas as mensagens de interface/erro abaixo para português do Brasil natural e claro. "
        "Preserve exatamente identificadores técnicos, marcadores de formato como %s, %d, %v e espaços finais. "
        "Não omita mensagens. Devolva JSON no esquema solicitado com o mesmo id de cada entrada. "
        "Não inclua explicações.\n" + json.dumps(batch, ensure_ascii=False)
    )
    proc = subprocess.run([
        "claude", "-p", "--disable-slash-commands", "--strict-mcp-config",
        "--model", "claude-sonnet-5", "--effort", "low", "--max-turns", "1",
        "--no-session-persistence", "--output-format", "json", "--json-schema", schema,
    ], input=prompt, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        cwd=Path.cwd(), timeout=180)
    if proc.returncode:
        raise SystemExit(f"Falha no lote {start}: {proc.stderr[-500:]}")
    result = json.loads(proc.stdout)
    if result.get("is_error"):
        raise SystemExit(f"Falha no lote {start}: {result.get('result', '')[-500:]}")
    answer = result.get("structured_output") or json.loads(result["result"])
    for entry in answer["items"]:
        translations[entry["id"]] = entry["pt"]
    print(f"Traduzidos: {len(translations)}/{len(items)}", flush=True)

if sorted(translations) != list(range(len(items))):
    raise SystemExit("Traduções faltando ou ids inválidos")

for i, (_, en) in enumerate(items):
    pt = translations[i]
    verbs = lambda s: re.findall(r'%(?:\[[0-9]+\])?[-+#0 ]*(?:[0-9]+)?(?:\.[0-9]+)?[a-zA-Z%]', s)
    if verbs(en) != verbs(pt):
        raise SystemExit(f"Marcadores alterados no id {i}: {verbs(en)} => {verbs(pt)}")

out = {items[i][0]: translations[i] for i in range(len(items))}
Path("/tmp/artex_pt_errors.json").write_text(json.dumps(out, ensure_ascii=False, indent=2))
print("Catálogo salvo em /tmp/artex_pt_errors.json")
