"""Traduz templates de log legados e os encaminha ao catálogo de idioma."""

import json
import re
import subprocess
from pathlib import Path

pattern=re.compile(r'log\.(?:Printf|Println|Print)\(\s*("(?:\\.|[^"\\])*")',re.M)
files=[p for p in Path('server').glob('*.go') if not p.name.endswith('_test.go')]
found=[]
for path in files:
    for match in pattern.finditer(path.read_text()):
        value=json.loads(match.group(1))
        if re.search('[\u3400-\u9fff\uac00-\ud7a3]',value): found.append(value)
unique=list(dict.fromkeys(found))
schema=json.dumps({"type":"object","properties":{"items":{"type":"array","items":{
    "type":"object","properties":{"id":{"type":"integer"},"pt":{"type":"string"}},
    "required":["id","pt"],"additionalProperties":False}}},"required":["items"],"additionalProperties":False})
partial=Path('/tmp/artex_pt_runtime_logs_partial.json')
translated={int(k):v for k,v in json.loads(partial.read_text()).items()} if partial.exists() else {}
for start in range(0,len(unique),40):
    if all(i in translated for i in range(start,min(start+40,len(unique)))): continue
    batch=[{'id':i,'source':unique[i]} for i in range(start,min(start+40,len(unique)))]
    prompt=('Traduza integralmente para português do Brasil estes templates de log de um programa. '
            'Preserve exatamente prefixos entre colchetes, nomes de ferramentas, identificadores, marcadores Go de formato '
            'como %s, %d, %v, %q e escapes. Não omita entradas. Devolva todos os ids no esquema JSON.\n'
            +json.dumps(batch,ensure_ascii=False))
    proc=subprocess.run(['claude','-p','--disable-slash-commands','--strict-mcp-config',
        '--model','claude-sonnet-5','--effort','low','--max-turns','3',
        '--no-session-persistence','--output-format','json','--json-schema',schema],
        input=prompt,text=True,stdout=subprocess.PIPE,stderr=subprocess.PIPE,cwd=Path.cwd(),timeout=180)
    if proc.returncode: raise SystemExit(f'Falha no lote {start}: {proc.stdout[-500:]}')
    result=json.loads(proc.stdout)
    answer=result.get('structured_output') or json.loads(result['result'])
    for item in answer['items']: translated[item['id']]=item['pt']
    partial.write_text(json.dumps(translated,ensure_ascii=False,indent=2))
    print(f'Traduzidos {len(translated)}/{len(unique)}',flush=True)
if sorted(translated)!=list(range(len(unique))): raise SystemExit('Traduções faltando')
draft={unique[i]:translated[i] for i in range(len(unique))}
Path('/tmp/artex_pt_runtime_logs.json').write_text(json.dumps(draft,ensure_ascii=False,indent=2))
verbs=lambda s:re.findall(r'%(?:\[[0-9]+\])?[-+#0 ]*(?:[0-9]+)?(?:\.[0-9]+)?[a-zA-Z%]',s)
for i,value in enumerate(unique):
    if verbs(value)!=verbs(translated[i]): print(f'Marcadores alterados no id {i}: {verbs(value)} => {verbs(translated[i])}')
print('Catálogo pronto; aplique scripts/apply_pt_runtime_logs.py depois de revisar.')
