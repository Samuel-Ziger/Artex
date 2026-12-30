"""Gera catálogo pt-BR para descrições de ferramentas internas."""

import json
import re
import subprocess
from pathlib import Path

seeds = json.loads(Path('/tmp/artex_tools.json').read_text())
entries = []
for seed in seeds:
    entries.append((seed['Desc'],seed['Key']))
    def visit(node, path=''):
        if isinstance(node,dict):
            for key,value in node.items():
                if key == 'description' and isinstance(value,str):
                    entries.append((value,seed['Key']+path))
                else:
                    visit(value,path+'/'+key)
        elif isinstance(node,list):
            for i,value in enumerate(node): visit(value,path+'/'+str(i))
    visit(seed['Schema'])
unique = list(dict.fromkeys(text for text,_ in entries))
context = {text:next(ctx for value,ctx in entries if value==text) for text in unique}
schema=json.dumps({"type":"object","properties":{"items":{"type":"array","items":{
    "type":"object","properties":{"id":{"type":"integer"},"pt":{"type":"string"}},
    "required":["id","pt"],"additionalProperties":False}}},"required":["items"],"additionalProperties":False})
translations={}
for start in range(0,len(unique),40):
    batch=[{'id':i,'key':context[unique[i]],'source':unique[i]} for i in range(start,min(start+40,len(unique)))]
    prompt=('Traduza para português do Brasil estas descrições de ferramentas e parâmetros de um sistema de testes de segurança. '
            'Preserve exatamente nomes de ferramentas, parâmetros, código, exemplos técnicos e marcadores como %s. '
            'Mantenha todas as restrições e instruções do texto; não resuma. Devolva todos os ids no esquema JSON.\n'
            +json.dumps(batch,ensure_ascii=False))
    proc=subprocess.run(['claude','-p','--disable-slash-commands','--strict-mcp-config',
        '--model','claude-sonnet-5','--effort','low','--max-turns','1',
        '--no-session-persistence','--output-format','json','--json-schema',schema],
        input=prompt,text=True,stdout=subprocess.PIPE,stderr=subprocess.PIPE,cwd=Path.cwd(),timeout=180)
    if proc.returncode: raise SystemExit(f'Falha no lote {start}: {proc.stdout[-500:]}')
    result=json.loads(proc.stdout)
    answer=result.get('structured_output') or json.loads(result['result'])
    for item in answer['items']: translations[item['id']]=item['pt']
    print(f'Traduzidos {len(translations)}/{len(unique)}',flush=True)
if sorted(translations)!=list(range(len(unique))): raise SystemExit('Traduções faltando')
out={unique[i]:translations[i] for i in range(len(unique))}
Path('/tmp/artex_pt_tools.json').write_text(json.dumps(out,ensure_ascii=False,indent=2))
