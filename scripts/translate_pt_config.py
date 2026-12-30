"""Gera traduções pt-BR para mensagens de configuração e logs legados."""

import json
import re
import subprocess
from pathlib import Path

source = Path("config/msg_i18n.go").read_text()
pattern = re.compile(r'^\s*("(?:\\.|[^"\\])*"):\s*\{\s*"en":\s*("(?:\\.|[^"\\])*")', re.M)
items = [(json.loads(a), json.loads(b)) for a, b in pattern.findall(source)]
if len(items) < 37:
    raise SystemExit(f"Catálogo incompleto: {len(items)} entradas")
schema = json.dumps({"type":"object","properties":{"items":{"type":"array","items":{
    "type":"object","properties":{"id":{"type":"integer"},"pt":{"type":"string"}},
    "required":["id","pt"],"additionalProperties":False}}},"required":["items"],"additionalProperties":False})
prompt = ("Traduza todas as mensagens de erro e log abaixo para português do Brasil. Preserve exatamente "
          "identificadores técnicos, marcadores de formato como %s, %d, %v e espaços finais. "
          "Retorne cada id uma única vez no esquema JSON solicitado.\n" +
          json.dumps([{"id": i, "en": en} for i, (_, en) in enumerate(items)], ensure_ascii=False))
proc = subprocess.run(["claude","-p","--disable-slash-commands","--strict-mcp-config",
    "--model","claude-sonnet-5","--effort","low","--max-turns","1",
    "--no-session-persistence","--output-format","json","--json-schema",schema],
    input=prompt,text=True,stdout=subprocess.PIPE,stderr=subprocess.PIPE,cwd=Path.cwd(),timeout=180)
if proc.returncode:
    raise SystemExit(f"Falha na tradução: {proc.stdout[-500:]}")
result = json.loads(proc.stdout)
answer = result.get("structured_output") or json.loads(result["result"])
translations = {entry["id"]:entry["pt"] for entry in answer["items"]}
if sorted(translations) != list(range(len(items))):
    raise SystemExit("Traduções faltando ou ids inválidos")
verbs = lambda s: re.findall(r'%(?:\[[0-9]+\])?[-+#0 ]*(?:[0-9]+)?(?:\.[0-9]+)?[a-zA-Z%]', s)
for i, (_, en) in enumerate(items):
    if verbs(en) != verbs(translations[i]):
        raise SystemExit(f"Marcadores alterados no id {i}: {verbs(en)} => {verbs(translations[i])}")
out = {items[i][0]:translations[i] for i in range(len(items))}
Path("/tmp/artex_pt_config.json").write_text(json.dumps(out,ensure_ascii=False,indent=2))
print(f"Traduzidas {len(items)} mensagens de configuração e logs")
