"""Traduz ferramentas internas legadas que não estão em BuiltinToolSeeds."""

import json
import subprocess
from pathlib import Path

rows=json.loads(Path('/tmp/artex_extra_tools.json').read_text())
known=json.loads(Path('/tmp/artex_pt_tools.json').read_text())
entries=[]
for row in rows:
    entries.append((row['description'],row['key']))
    def visit(node,path=''):
        if isinstance(node,dict):
            for k,v in node.items():
                if k=='description' and isinstance(v,str): entries.append((v,row['key']+path))
                else: visit(v,path+'/'+k)
        elif isinstance(node,list):
            for i,v in enumerate(node): visit(v,path+'/'+str(i))
    visit(row['schema'])
unique=list(dict.fromkeys(value for value,_ in entries if value not in known))
context={value:next(ctx for text,ctx in entries if text==value) for value in unique}
schema=json.dumps({"type":"object","properties":{"items":{"type":"array","items":{
    "type":"object","properties":{"id":{"type":"integer"},"pt":{"type":"string"}},
    "required":["id","pt"],"additionalProperties":False}}},"required":["items"],"additionalProperties":False})
translated={}
for start in range(0,len(unique),40):
    batch=[{'id':i,'key':context[unique[i]],'source':unique[i]} for i in range(start,min(start+40,len(unique)))]
    prompt=('Traduza integralmente para português do Brasil as descrições de ferramentas e parâmetros abaixo. '
            'Preserve exatamente nomes de ferramentas, parâmetros, identificadores, valores de enum e exemplos de código. '
            'Não resuma nem omita restrições. Devolva todos os ids no esquema JSON.\n'+json.dumps(batch,ensure_ascii=False))
    proc=subprocess.run(['claude','-p','--disable-slash-commands','--strict-mcp-config',
        '--model','claude-sonnet-5','--effort','low','--max-turns','1',
        '--no-session-persistence','--output-format','json','--json-schema',schema],
        input=prompt,text=True,stdout=subprocess.PIPE,stderr=subprocess.PIPE,cwd=Path.cwd(),timeout=180)
    if proc.returncode: raise SystemExit(f'Falha no lote {start}: {proc.stdout[-500:]}')
    result=json.loads(proc.stdout)
    answer=result.get('structured_output') or json.loads(result['result'])
    for item in answer['items']: translated[item['id']]=item['pt']
    print(f'Traduzidos {len(translated)}/{len(unique)}',flush=True)
if sorted(translated)!=list(range(len(unique))): raise SystemExit('Traduções faltando')
Path('/tmp/artex_pt_extra_tools.json').write_text(json.dumps({unique[i]:translated[i] for i in range(len(unique))},ensure_ascii=False,indent=2))
