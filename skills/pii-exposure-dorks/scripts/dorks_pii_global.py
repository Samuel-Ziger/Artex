#!/usr/bin/env python3
"""
Localizador de arquivos com dados pessoais expostos — Bug Bounty multi-país.
Gera dorks (agrupados com OR e ordenados por sinal) + template de relatório.
Não consulta buscador. Não baixa arquivos. Não exporta dados.

Uso:
  python dorks_pii_global.py --dominio alvo.com --regiao br --out dorks.md
  python dorks_pii_global.py --dominio alvo.com --regiao br,us --perfil pii --out dorks.txt
  python dorks_pii_global.py --dominio alvo.com --regiao all --exclude blog,shop --template relatorio.md
  python dorks_pii_global.py --dominio alvo.com --regiao us --template report.md --idioma en
  python dorks_pii_global.py --dominio alvo.com --regiao br --expandir --out detalhe.csv

A extensão de --out define o formato:
  .txt            um dork por linha, do maior sinal para o menor
  .md             checklist por prioridade, com link para abrir a busca
  .csv / .jsonl   prioridade, categoria, dork, url, nota

Requer Python 3.8+.
"""

from __future__ import annotations

import argparse
import csv
import io
import itertools
import json
import re
import sys
from dataclasses import dataclass, replace
from datetime import date
from pathlib import Path
from typing import Iterable, Iterator, Sequence
from urllib.parse import quote_plus, urlsplit

# O Google lê até 32 palavras por consulta e ignora o que vier depois (ver Orcamento).
LIMITE_PALAVRAS = 32
PERFIS = ("pii", "infra", "segredos")

# ========== EXTENSÕES ==========
# `intext:` só casa em formato cujo conteúdo o Google extrai: texto puro e alguns
# codificados (PDF, Office, OpenDocument). Para o resto vale buscar pela extensão
# ou pelo nome do arquivo, nunca pelo conteúdo.
PLANILHA = ["xls", "xlsx", "csv", "ods", "tsv"]
DOCUMENTO = ["pdf", "doc", "docx", "rtf", "odt"]
APRESENTACAO = ["ppt", "pptx", "odp"]
DADOS = ["json", "xml", "txt", "log", "sql"]
CONFIG = ["env", "conf", "cfg", "ini", "yml", "yaml"]

# Raras em site público: qualquer resultado merece olhar, sem filtro de conteúdo.
BANCO_BACKUP = ["sql", "db", "sqlite", "sqlite3", "mdb", "accdb", "dbf",
                "bak", "backup", "old", "orig", "save", "dump"]
CHAVE_CONFIG = ["env", "pem", "key", "p12", "pfx", "conf", "cfg", "ini"]
COMPACTADO = ["zip", "tar", "gz", "tgz", "bz2", "7z", "rar"]

# Comuns demais para olhar sem filtro: só com nome de arquivo suspeito.
COMUNS_POR_NOME = {
    "planilha": PLANILHA + ["xlsm", "xlsb"],
    "documento": DOCUMENTO + APRESENTACAO,
    "dados": ["json", "xml", "txt", "log", "ndjson", "jsonl", "yaml", "yml"],
}
CONFIG_POR_NOME = ["json", "xml", "yml", "yaml", "ini", "conf", "env", "txt", "bak", "old"]

# ========== IDENTIDADE POR PAÍS ==========
TERMOS_IDENTIDADE = {
    "br": ["cpf", "cnpj", "rg", "pis", "pasep", "titulo de eleitor", "cnh"],
    "us": ["ssn", "social security", "ein", "driver license", "passport number"],
    "uk": ["nin", "national insurance", "nhs number", "passport number"],
    "ca": ["sin", "social insurance number", "health card"],
    "mx": ["curp", "rfc", "ine", "nss"],
    "ar": ["cuit", "cuil", "dni"],
    "cl": ["rut", "run"],
    "co": ["cedula", "nit"],
    "pe": ["dni", "ruc"],
    "es": ["dni", "nie", "nif", "cif"],
    "pt": ["nif", "cc", "bi"],
    "fr": ["insee", "nir", "siret", "siren"],
    "de": ["steuer id", "steuerid", "sozialversicherungsnummer"],
    "it": ["codice fiscale", "partita iva"],
    "nl": ["bsn", "burgerservicenummer"],
    "be": ["rijksregisternummer", "nationaal nummer"],
    "ch": ["ahv", "avs"],
    "at": ["svnr"],
    "se": ["personnummer"],
    "no": ["fodselsnummer"],
    "dk": ["cpr"],
    "fi": ["henkilotunnus"],
    "pl": ["pesel", "nip"],
    "ru": ["snils", "inn"],
    "in": ["aadhaar", "pan", "voter id", "passport"],
    "cn": ["id card", "shenfenzheng"],
    "jp": ["my number", "koseki"],
    "kr": ["resident registration"],
    "au": ["tfn", "medicare", "abn"],
    "nz": ["ird number"],
    "za": ["id number", "passport"],
    "ng": ["nin", "bvn"],
    "ke": ["national id"],
    "il": ["teudat zehut"],
    "tr": ["tc kimlik", "vergi"],
    "ae": ["emirates id"],
    "sa": ["iqama", "national id"],
    "sg": ["nric", "fin"],
    "my": ["mykad"],
    "id": ["nik", "npwp"],
    "ph": ["tin", "sss"],
    "th": ["national id"],
    "vn": ["cmnd", "cccd"],
}

# Siglas que também são palavra comum (ou sigla de outra coisa). Num grupo OR, uma
# delas casa com quase tudo e afoga as demais: vão em consulta própria, com duas
# âncoras e prioridade baixa. Lista de julgamento — ajuste ao idioma do alvo.
AMBIGUOS = {"sin", "pan", "run", "fin", "tin", "bi", "cc", "inn", "ein", "nie",
            "ine", "cpr", "rfc", "my number",
            "pis"}  # PIS/COFINS aparece em toda planilha fiscal brasileira

# Valem para qualquer país.
IDENTIDADE_UNIVERSAL = ["data de nascimento", "date of birth", "dob", "passaporte", "passport"]

# ========== ÂNCORAS E DEMAIS TERMOS ==========
# Âncoras são cabeçalhos de coluna que acompanham dado pessoal. Nunca saem sozinhas:
# `filetype:pdf intext:"email"` casa com qualquer PDF institucional.
ANCORA_NOME = ["nome", "name"]  # já cobrem "nome completo" e "full name"
ANCORA_EMAIL = ["email", "e-mail"]
ANCORA_CONTATO = ["telefone", "phone", "celular", "mobile", "endereco", "address"]

FINANCEIRO = ["cartao", "credit card", "card number", "iban", "swift"]
SEGREDOS = ["senha", "password", "passwd", "secret", "token", "api_key"]

NOMES_ARQUIVO = [
    "clientes", "customers", "users", "usuarios", "cadastro",
    "leads", "contatos", "contacts", "backup", "dump", "export",
    "database", "db", "prod", "producao", "homolog", "teste",
    "employees", "funcionarios", "rh", "hr", "payroll", "folha",
    "accounts", "contas", "members", "membros",
]

PALAVRAS_LISTAGEM = ["backup", "dump", "database", "customers", "users",
                     "clients", "exports", "confidential", "private"]

# Mapeamento país -> nome do documento (para o template de relatório)
NOME_DOCUMENTO = {
    "br": "CPF/RG/CNPJ", "us": "SSN/EIN", "uk": "NIN/NHS",
    "ca": "SIN", "mx": "CURP/RFC", "ar": "CUIT/DNI",
    "cl": "RUT", "co": "Cédula/NIT", "pe": "DNI/RUC",
    "es": "DNI/NIE/NIF", "pt": "NIF/CC", "fr": "INSEE/SIRET",
    "de": "Steuer-ID", "it": "Codice Fiscale", "nl": "BSN",
    "be": "Rijksregisternummer", "ch": "AHV", "at": "SVNR",
    "se": "Personnummer", "no": "Fødselsnummer", "dk": "CPR",
    "fi": "Henkilötunnus", "pl": "PESEL/NIP", "ru": "SNILS/INN",
    "in": "Aadhaar/PAN", "cn": "ID Card", "jp": "My Number",
    "kr": "RRN", "au": "TFN/Medicare", "nz": "IRD",
    "za": "ID Number", "ng": "NIN/BVN", "ke": "National ID",
    "il": "Teudat Zehut", "tr": "TC Kimlik", "ae": "Emirates ID",
    "sa": "Iqama", "sg": "NRIC/FIN", "my": "MyKad",
    "id": "NIK/NPWP", "ph": "TIN/SSS", "th": "National ID",
    "vn": "CMND/CCCD",
}

ROTULO_PRIORIDADE = {
    1: "P1 — olhar primeiro",
    2: "P2 — depois",
    3: "P3 — ruidoso, só se sobrar tempo",
}


# ========== MODELO ==========
@dataclass(frozen=True)
class Grupo:
    """Alternativas unidas por OR sob o mesmo operador.

    `ancora=True` marca um grupo de apoio, que --expandir não desdobra.
    """
    op: str  # "filetype", "intext", "intitle", "inurl" ou "" (palavra solta)
    valores: tuple[str, ...]
    ancora: bool = False

    def item(self, valor: str) -> str:
        if self.op in ("intext", "intitle"):
            return f'{self.op}:"{valor}"'
        if self.op == "":
            return f'"{valor}"' if " " in valor else valor
        return f"{self.op}:{valor}"

    def com(self, valores: Iterable[str]) -> Grupo:
        return replace(self, valores=tuple(valores))

    def __str__(self) -> str:
        itens = [self.item(v) for v in self.valores]
        return itens[0] if len(itens) == 1 else "(" + " OR ".join(itens) + ")"


@dataclass(frozen=True)
class Receita:
    """`base AND grupo AND grupo...`. O último grupo é o que se reparte em blocos."""
    prioridade: int
    categoria: str
    grupos: tuple[Grupo, ...]
    nota: str = ""


@dataclass(frozen=True)
class Dork:
    prioridade: int
    categoria: str
    consulta: str
    nota: str = ""

    @property
    def url(self) -> str:
        return "https://www.google.com/search?q=" + quote_plus(self.consulta)

    def __str__(self) -> str:
        return self.consulta


class SemEspaco(ValueError):
    """A parte fixa da consulta já estoura o limite de palavras."""


# ========== MONTAGEM DAS CONSULTAS ==========
_SITE = re.compile(r"-?\bsite:\S+")
_OPERADOR = re.compile(r"-?\b(?:site|filetype|intext|intitle|inurl):")
_PALAVRA = re.compile(r"[^\W_]+")


@dataclass(frozen=True)
class Orcamento:
    """Limite de palavras por consulta e a regra para contá-las.

    O Google lê até `limite` palavras e ignora o resto, mas não documenta a conta.
      segura=True   OR conta e cada pedaço do host conta. Não estoura sob nenhuma leitura.
      segura=False  OR não conta e cada `site:` conta uma só, como indica uma medição
                    informal de nov/2026. Dá menos consultas; confirme antes de confiar.
    Nas duas, cada palavra de uma frase entre aspas conta uma.
    """
    limite: int = LIMITE_PALAVRAS
    segura: bool = True

    @property
    def ou(self) -> int:
        """Quanto custa cada OR."""
        return 1 if self.segura else 0

    def custo(self, consulta: str) -> int:
        if not self.segura:
            consulta = _SITE.sub(" x ", consulta)
        palavras = _PALAVRA.findall(_OPERADOR.sub(" ", consulta))
        return len(palavras) if self.segura else sum(p != "OR" for p in palavras)


def combinar(base: str, fixos: Sequence[Grupo], variavel: Grupo, orc: Orcamento) -> list[str]:
    """Reparte `variavel` em blocos OR para cada consulta caber no orçamento.

    Se não couber nem um item, parte ao meio o grupo fixo mais caro e tenta de novo.
    """
    prefixo = " ".join([base, *map(str, fixos)])
    livre = orc.limite - orc.custo(prefixo)
    maior = max(orc.custo(variavel.item(v)) for v in variavel.valores)
    if livre < maior:
        divisiveis = [i for i, g in enumerate(fixos) if len(g.valores) > 1]
        if not divisiveis:
            raise SemEspaco(
                f"a consulta não cabe em {orc.limite} palavras (só a parte fixa gasta "
                f"{orc.custo(prefixo)}): {prefixo}"
            )
        i = max(divisiveis, key=lambda k: orc.custo(str(fixos[k])))
        grupo, meio = fixos[i], (len(fixos[i].valores) + 1) // 2
        return [
            consulta
            for parte in (grupo.valores[:meio], grupo.valores[meio:])
            for consulta in combinar(
                base, [*fixos[:i], grupo.com(parte), *fixos[i + 1:]], variavel, orc
            )
        ]

    def repartir(teto: int) -> list[list[str]]:
        blocos: list[list[str]] = [[]]
        gasto = 0
        for valor in variavel.valores:
            c = orc.custo(variavel.item(valor))
            ou = orc.ou if blocos[-1] else 0
            if blocos[-1] and gasto + ou + c > teto:
                blocos.append([])
                gasto, ou = 0, 0
            blocos[-1].append(valor)
            gasto += ou + c
        return blocos

    # Enche até o limite para saber quantas consultas são necessárias; depois procura
    # o menor teto que dá essa mesma quantidade, para os blocos saírem de tamanho parecido.
    necessarias = len(repartir(livre))
    baixo, alto = maior, livre
    while baixo < alto:
        meio = (baixo + alto) // 2
        if len(repartir(meio)) <= necessarias:
            alto = meio
        else:
            baixo = meio + 1
    return [f"{prefixo} {variavel.com(bloco)}" for bloco in repartir(baixo)]


def normalizar_alvo(valor: str) -> tuple[str, str]:
    """'https://WWW.Alvo.com:443/docs/' -> ('www.alvo.com', '/docs')."""
    bruto = valor.strip()
    partes = urlsplit(bruto if "://" in bruto else "//" + bruto)
    host = (partes.hostname or "").strip(".")
    if host.startswith("*."):
        host = host[2:]
    if not re.fullmatch(r"(?:[^\W_](?:[^\W_]|-)*\.)+[^\W_]{2,}", host):
        raise ValueError(f"não parece um domínio: {valor!r}")
    return host, partes.path.rstrip("/")


def montar_base(dominio: str, so_subdominios: bool = False, exclude: Iterable[str] = ()) -> str:
    """Monta `site:` e as exclusões.

    `site:alvo.com` já inclui todos os subdomínios. `so_subdominios` gera
    `site:*.alvo.com`, que deixa o domínio raiz de fora.
    """
    host, caminho = normalizar_alvo(dominio)
    partes = [f"site:{'*.' if so_subdominios else ''}{host}{caminho}"]
    for bruto in exclude:
        ex = bruto.strip()
        if not ex:
            continue
        rotulo, barra, resto = ex.partition("/")
        if "://" not in ex and "." not in rotulo:  # "blog" -> blog.alvo.com
            ex = f"{rotulo}.{host}{barra}{resto}"
        ex_host, ex_caminho = normalizar_alvo(ex)
        if ex_host == host and not ex_caminho:
            raise ValueError(f"a exclusão {bruto!r} remove o alvo inteiro")
        parte = f"-site:{ex_host}{ex_caminho}"
        if parte not in partes:
            partes.append(parte)
    return " ".join(partes)


def planejar(regioes: Sequence[str], perfis: Iterable[str] = PERFIS) -> list[Receita]:
    """Monta as receitas de consulta para as regiões e perfis pedidos."""
    perfis = set(perfis)
    ident = list(dict.fromkeys(t for r in regioes for t in TERMOS_IDENTIDADE[r]))
    claros = list(dict.fromkeys([t for t in ident if t not in AMBIGUOS] + IDENTIDADE_UNIVERSAL))
    ambiguos = [t for t in ident if t in AMBIGUOS]

    def ext(valores: Sequence[str]) -> Grupo:
        return Grupo("filetype", tuple(valores))

    def texto(valores: Sequence[str], ancora: bool = False) -> Grupo:
        return Grupo("intext", tuple(valores), ancora)

    def url(valores: Sequence[str]) -> Grupo:
        return Grupo("inurl", tuple(valores))

    indice = Grupo("intitle", ("index of",), ancora=True)
    nome = texto(ANCORA_NOME, ancora=True)
    email = texto(ANCORA_EMAIL, ancora=True)
    contato = texto(ANCORA_CONTATO, ancora=True)
    nome_ou_email = texto(ANCORA_NOME + ANCORA_EMAIL, ancora=True)
    nomes = url(NOMES_ARQUIVO)

    plano: list[Receita] = []

    def add(prioridade: int, categoria: str, *grupos: Grupo, nota: str = "") -> None:
        plano.append(Receita(prioridade, categoria, grupos, nota))

    if "pii" in perfis:
        add(1, "pii/planilha+identidade", ext(PLANILHA), texto(claros),
            nota="planilha com coluna de documento")
        add(2, "pii/dados+identidade", ext(DADOS), nome_ou_email, texto(claros),
            nota="export ou dump com documento + nome/e-mail")
        add(2, "pii/documento+identidade", ext(DOCUMENTO), nome_ou_email, texto(claros),
            nota="lista ou formulário em PDF/Word")
        add(2, "pii/planilha+contato", nome, email, contato, ext(PLANILHA),
            nota="nome + e-mail + telefone/endereço, sem documento")
        add(2, "pii/planilha+financeiro", ext(PLANILHA), nome_ou_email, texto(FINANCEIRO),
            nota="dado de cartão ou conta")
        add(3, "pii/dados+contato", nome, email, contato, ext(DADOS),
            nota="nome + e-mail + telefone/endereço em JSON/XML/SQL/log")
        add(3, "pii/apresentacao+identidade", ext(APRESENTACAO), nome_ou_email, texto(claros),
            nota="slide com documento + nome/e-mail")
        if ambiguos:
            add(3, "pii/planilha+sigla-ambigua", ext(PLANILHA), nome, email, texto(ambiguos),
                nota="sigla que também é palavra comum: confira o contexto")

    if "infra" in perfis:
        add(1, "infra/listagem", indice, Grupo("", tuple(PALAVRAS_LISTAGEM)),
            nota="diretório aberto com nome suspeito")
        add(1, "infra/listagem", indice, nota="qualquer diretório aberto")
        add(1, "infra/banco-backup", ext(BANCO_BACKUP),
            nota="banco ou backup público: qualquer resultado merece olhar")
        add(1, "infra/compactado+nome", ext(COMPACTADO), nomes,
            nota="conteúdo não é indexado: o sinal está no nome")
        add(2, "infra/compactado", ext(COMPACTADO),
            nota="todo compactado público; desdobre se vier muito")
        add(2, "infra/sql", ext(["sql"]), texto(["INSERT INTO", "CREATE TABLE"]),
            nota="dump SQL servido como texto")
        add(2, "infra/listagem-iis", texto(["To Parent Directory"]),
            nota="listagem de diretório do IIS")
        for familia, extensoes in COMUNS_POR_NOME.items():
            add(2, f"infra/{familia}+nome", ext(extensoes), nomes,
                nota="formato comum com nome de arquivo suspeito")
        add(3, "infra/git", indice, texto([".git"]), nota="repositório exposto")
        add(3, "infra/painel", url(["phpmyadmin", "adminer"]), nota="painel de banco")
        add(3, "infra/config+nome", url(["config"]), ext(CONFIG_POR_NOME),
            nota="arquivo de configuração pelo nome")

    if "segredos" in perfis:
        add(1, "segredos/chave-config", ext(CHAVE_CONFIG),
            nota="segredo, não PII: relatório próprio")
        add(1, "segredos/config+termo", ext(CONFIG), texto(SEGREDOS),
            nota="segredo, não PII: relatório próprio")
        add(2, "segredos/texto+termo", ext(["log", "txt", "sql", "json", "xml"]), texto(SEGREDOS),
            nota="segredo, não PII: relatório próprio")

    return plano


def _em_partes(valores: Sequence[str], k: int) -> list[Sequence[str]]:
    """Reparte `valores` em k fatias contíguas de tamanho o mais parecido possível."""
    tamanho, sobra = divmod(len(valores), k)
    partes, inicio = [], 0
    for i in range(k):
        fim = inicio + tamanho + (1 if i < sobra else 0)
        partes.append(valores[inicio:fim])
        inicio = fim
    return partes


def _menos_consultas(base: str, fixos: Sequence[Grupo], variavel: Grupo, orc: Orcamento) -> list[str]:
    """Um grupo fixo grande (as extensões) deixa pouco espaço para o variável e multiplica
    as consultas. Testa reparti-lo em 1..n fatias e fica com o que der menos consultas."""
    candidatos = [i for i, g in enumerate(fixos) if not g.ancora and len(g.valores) > 1]
    if not candidatos:
        return combinar(base, fixos, variavel, orc)
    i = max(candidatos, key=lambda k: orc.custo(str(fixos[k])))
    grupo = fixos[i]
    melhor: list[str] | None = None
    erro: SemEspaco | None = None
    for k in range(1, len(grupo.valores) + 1):
        try:
            tentativa = [
                consulta
                for parte in _em_partes(grupo.valores, k)
                for consulta in combinar(
                    base, [*fixos[:i], grupo.com(parte), *fixos[i + 1:]], variavel, orc
                )
            ]
        except SemEspaco as e:
            erro = e
            continue
        if melhor is None or len(tentativa) < len(melhor):
            melhor = tentativa
    if melhor is None:
        raise erro if erro else SemEspaco("consulta sem espaço")
    return melhor


def _materializar(base: str, receita: Receita, orc: Orcamento, expandir: bool) -> Iterator[str]:
    if expandir:  # um valor por grupo; âncoras continuam agrupadas
        eixos = [[g] if g.ancora else [g.com([v]) for v in g.valores] for g in receita.grupos]
        for grupos in itertools.product(*eixos):
            *fixos, variavel = grupos
            yield from combinar(base, fixos, variavel, orc)
    else:
        *fixos, variavel = receita.grupos
        yield from _menos_consultas(base, fixos, variavel, orc)


def gerar_dorks(
    dominio: str,
    regioes: Sequence[str],
    *,
    so_subdominios: bool = False,
    exclude: Iterable[str] = (),
    perfis: Iterable[str] = PERFIS,
    orcamento: Orcamento = Orcamento(),
    expandir: bool = False,
    sem_espaco: list[str] | None = None,
) -> list[Dork]:
    """Dorks sem repetição, do maior sinal para o menor.

    Uma base cara (domínio longo, muitas exclusões) pode não deixar espaço para
    alguma categoria. Se `sem_espaco` for uma lista, essas categorias são anotadas
    nela e puladas; sem ela, a primeira que não couber levanta SemEspaco.
    """
    base = montar_base(dominio, so_subdominios, exclude)
    unicos: dict[str, Dork] = {}
    for receita in planejar(regioes, perfis):
        try:
            consultas = list(_materializar(base, receita, orcamento, expandir))
        except SemEspaco:
            if sem_espaco is None:
                raise
            if receita.categoria not in sem_espaco:
                sem_espaco.append(receita.categoria)
            continue
        for consulta in consultas:
            unicos.setdefault(
                consulta, Dork(receita.prioridade, receita.categoria, consulta, receita.nota)
            )
    return sorted(unicos.values(), key=lambda d: d.prioridade)  # sorted() é estável


# ========== SAÍDA ==========
def _markdown(dorks: Sequence[Dork], titulo: str, resumo: str) -> str:
    linhas = [f"# Dorks — {titulo}", "", resumo, ""]
    for prioridade, do_nivel in itertools.groupby(dorks, key=lambda d: d.prioridade):
        linhas += [f"## {ROTULO_PRIORIDADE[prioridade]}", ""]
        for categoria, da_categoria in itertools.groupby(do_nivel, key=lambda d: d.categoria):
            da_categoria = list(da_categoria)
            notas = " · ".join(dict.fromkeys(d.nota for d in da_categoria if d.nota))
            linhas += [f"### {categoria}" + (f" — {notas}" if notas else ""), ""]
            linhas += [f"- [ ] `{d.consulta}` · [abrir]({d.url})" for d in da_categoria]
            linhas.append("")
    return "\n".join(linhas)


def _csv(dorks: Sequence[Dork]) -> str:
    saida = io.StringIO()
    escritor = csv.writer(saida, lineterminator="\n")
    escritor.writerow(["prioridade", "categoria", "dork", "url", "nota"])
    escritor.writerows([d.prioridade, d.categoria, d.consulta, d.url, d.nota] for d in dorks)
    return saida.getvalue()


def _jsonl(dorks: Sequence[Dork]) -> str:
    return "".join(
        json.dumps(
            {"prioridade": d.prioridade, "categoria": d.categoria, "dork": d.consulta,
             "url": d.url, "nota": d.nota},
            ensure_ascii=False,
        ) + "\n"
        for d in dorks
    )


def escrever_dorks(dorks: Sequence[Dork], destino: Path, titulo: str, resumo: str) -> None:
    formato = destino.suffix.lower()
    if formato == ".md":
        conteudo = _markdown(dorks, titulo, resumo)
    elif formato == ".csv":
        conteudo = _csv(dorks)
    elif formato == ".jsonl":
        conteudo = _jsonl(dorks)
    else:
        conteudo = "\n".join(d.consulta for d in dorks) + "\n"
    destino.write_text(conteudo, encoding="utf-8")


# ========== TEMPLATE DE RELATÓRIO ==========
# Severidade: os vetores abaixo são o caso típico (rede, sem autenticação, só
# confidencialidade). CWE-200 fica de fora de propósito: o MITRE desaconselha o
# mapeamento para ele por ser genérico demais.
TEMPLATE_PT = """# Exposição de dados pessoais — arquivo público sem autenticação

## Resumo
Arquivo contendo dados pessoais ({documento}) acessível publicamente em `{dominio}`, sem autenticação.

## Severidade
- **CVSS** (use a versão que o programa pede):
  - 3.1 — `CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N` = 7.5 (High) para base grande ou dado sensível;
    com `C:L` = 5.3 (Medium) para poucos registros ou dado de baixo risco.
  - 4.0 — `CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:H/VI:N/VA:N/SC:N/SI:N/SA:N` = 8.7 (High);
    com `VC:L` = 6.9 (Medium).
- **CWE** (o mais específico que o programa aceitar):
  CWE-538 (informação sensível em arquivo acessível externamente) · CWE-552 (arquivo ou diretório
  acessível a terceiros) · CWE-548 (listagem de diretório) · CWE-530 (arquivo de backup exposto) ·
  CWE-359 (exposição de dados pessoais)
- **OWASP Top 10:2025:** A01 — Broken Access Control
  (A02 — Security Misconfiguration se a causa for listagem de diretório ou backup esquecido)

## Alvo
- **URL do arquivo:** `<URL_AQUI>`
- **Domínio:** `{dominio}`
- **Região/país dos dados:** `{regiao}`
- **Tipo de documento exposto:** `{documento}`
- **Como foi encontrado:** busca pública — `<DORK_USADO>`

## Passos para reproduzir
1. Abrir a URL acima em uma janela anônima (sem login).
2. O arquivo é baixado/visualizado diretamente, sem autenticação.
3. O conteúdo inclui as colunas/campos: `nome, {documento}, email, telefone` (ajuste conforme o achado).

## Evidência (REDIGIDA — nunca incluir dados reais)
- **Verificado em (UTC):** `<AAAA-MM-DD HH:MM>`
- **Resposta do servidor** (`curl -sI <URL>`): status `<...>`, `Content-Type: <...>`,
  `Content-Length: <...>`, `Last-Modified: <...>`
- **Amostra:** só os nomes das colunas; se o programa pedir registro, totalmente mascarado.

> ⚠️ **Importante:** não anexe o arquivo completo, nem prints com dados legíveis, e não hospede
> evidência fora da plataforma. Vale a política do programa; sem regra específica, o mínimo
> necessário para demonstrar o impacto.

## Manuseio dos dados
- **O que foi acessado:** `<só cabeçalhos HTTP | primeiros N bytes | ...>`
- **Cópias locais:** `<nenhuma | apagadas em AAAA-MM-DD>`
- **Teste interrompido ao identificar dados pessoais:** `<sim | não — motivo>`

## Impacto
Exposição de dados pessoais de aproximadamente `N` titulares (estimar pelo tamanho
do arquivo, não pelo conteúdo). Dados incluem `{documento}`, e-mail e telefone,
sujeitos a LGPD/GDPR e demais legislações de proteção de dados. Qualquer pessoa com a
URL, ou que repita a mesma busca, obtém o arquivo.

## Recomendação
- Remover o arquivo do servidor público imediatamente.
- Restringir acesso via autenticação e autorização.
- Revisar permissões de diretório e regras de backup/exportação.
- Depois de remover, pedir a retirada da URL do índice dos buscadores.
- Verificar nos logs se houve acesso de terceiros ao arquivo.
- Notificar o DPO/encarregado de dados se aplicável.

## Anexos
- Screenshot redigido (dados mascarados).
- Saída do `curl -sI`.

---
*Gerado em: {data}*
*Pesquisador: <SEU_NOME>*
*Programa: <NOME_DO_PROGRAMA>*
"""

TEMPLATE_EN = """# Personal data exposure — publicly accessible file without authentication

## Summary
A file containing personal data ({documento}) is publicly accessible on `{dominio}` without authentication.

## Severity
- **CVSS** (use the version the program asks for):
  - 3.1 — `CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N` = 7.5 (High) for a large data set or sensitive data;
    with `C:L` = 5.3 (Medium) for a few records or low-risk data.
  - 4.0 — `CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:H/VI:N/VA:N/SC:N/SI:N/SA:N` = 8.7 (High);
    with `VC:L` = 6.9 (Medium).
- **CWE** (the most specific one the program accepts):
  CWE-538 (sensitive information in an externally accessible file) · CWE-552 (files or directories
  accessible to external parties) · CWE-548 (directory listing) · CWE-530 (exposed backup file) ·
  CWE-359 (exposure of private personal information)
- **OWASP Top 10:2025:** A01 — Broken Access Control
  (A02 — Security Misconfiguration if the cause is a directory listing or a forgotten backup)

## Target
- **File URL:** `<URL_HERE>`
- **Domain:** `{dominio}`
- **Country/region of the data:** `{regiao}`
- **Type of identifier exposed:** `{documento}`
- **How it was found:** public search — `<DORK_USED>`

## Steps to reproduce
1. Open the URL above in a private window (not logged in).
2. The file is downloaded/displayed directly, without authentication.
3. The content includes the columns/fields: `name, {documento}, email, phone` (adjust to the finding).

## Evidence (REDACTED — never include real data)
- **Verified at (UTC):** `<YYYY-MM-DD HH:MM>`
- **Server response** (`curl -sI <URL>`): status `<...>`, `Content-Type: <...>`,
  `Content-Length: <...>`, `Last-Modified: <...>`
- **Sample:** column names only; if the program asks for a record, fully masked.

> ⚠️ **Important:** do not attach the full file or screenshots with readable data, and do not host
> evidence outside the platform. The program policy applies; without a specific rule, the minimum
> needed to demonstrate impact.

## Data handling
- **What was accessed:** `<HTTP headers only | first N bytes | ...>`
- **Local copies:** `<none | deleted on YYYY-MM-DD>`
- **Testing stopped once personal data was identified:** `<yes | no — reason>`

## Impact
Exposure of personal data of approximately `N` data subjects (estimated from the file
size, not from its content). The data includes `{documento}`, email and phone number,
subject to LGPD/GDPR and other applicable data protection laws. Anyone with the URL, or
who repeats the same search, can retrieve the file.

## Recommendation
- Remove the file from the public server immediately.
- Restrict access with authentication and authorization.
- Review directory permissions and backup/export routines.
- After removal, request that search engines drop the URL from their index.
- Check the access logs for third-party access to the file.
- Notify the DPO if applicable.

## Attachments
- Redacted screenshot (masked data).
- Output of `curl -sI`.

---
*Generated on: {data}*
*Researcher: <YOUR_NAME>*
*Program: <PROGRAM_NAME>*
"""

TEMPLATES = {"pt": TEMPLATE_PT, "en": TEMPLATE_EN}


def gerar_template(dominio: str, regioes: Sequence[str], out: str, idioma: str = "pt") -> None:
    """Gera um bloco de relatório. Com várias regiões, país e documento ficam para preencher."""
    host, _ = normalizar_alvo(dominio)
    if len(regioes) == 1:
        regiao, documento = regioes[0], NOME_DOCUMENTO[regioes[0]]
    elif idioma == "en":
        regiao, documento = "<COUNTRY>", "<IDENTIFIER_TYPE>"
    else:
        regiao, documento = "<PAÍS>", "<TIPO_DE_DOCUMENTO>"
    texto = TEMPLATES[idioma].format(
        dominio=host, regiao=regiao, documento=documento, data=date.today().isoformat()
    )
    if 1 < len(regioes) <= 12:  # lembrete que não aparece no Markdown renderizado
        referencia = "; ".join(f"{r} = {NOME_DOCUMENTO[r]}" for r in regioes)
        texto += f"\n<!-- {referencia} -->\n"
    Path(out).write_text(texto, encoding="utf-8")
    print(f"[+] Template de relatório gerado: {out} ({idioma})")


# ========== CLI ==========
def main(argv: Sequence[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Dorks PII multi-país — Bug Bounty",
        epilog="Regiões: " + ", ".join(TERMOS_IDENTIDADE),
    )
    parser.add_argument("--dominio", required=True,
                        help="Domínio ou host in-scope (site:alvo.com já inclui os subdomínios)")
    parser.add_argument("--regiao", default="br", help="Países separados por vírgula ou 'all'")
    parser.add_argument("--perfil", default="all",
                        help=f"Perfis separados por vírgula ({', '.join(PERFIS)}) ou 'all'")
    parser.add_argument("--so-subdominios", action="store_true",
                        help="Buscar só em subdomínios (site:*.alvo.com), sem o domínio raiz")
    parser.add_argument("--wildcard", action="store_true",
                        help="Obsoleto e sem efeito: subdomínios já entram por padrão")
    parser.add_argument("--exclude", default="",
                        help="Subdomínios, hosts ou caminhos a excluir, separados por vírgula")
    parser.add_argument("--expandir", action="store_true",
                        help="Uma extensão e um termo por dork, para desdobrar um grupo com resultado demais")
    parser.add_argument("--max-palavras", type=int, default=LIMITE_PALAVRAS,
                        help=f"Limite de palavras por consulta (padrão: {LIMITE_PALAVRAS})")
    parser.add_argument("--contagem", choices=("segura", "medida"), default="segura",
                        help="Como contar as palavras: 'segura' conta o OR e cada pedaço do host; "
                             "'medida' segue medição informal de nov/2026 (OR não conta, cada site: conta uma)")
    parser.add_argument("--out", default="dorks_pii_global.txt",
                        help="Arquivo de saída; a extensão define o formato (.txt, .md, .csv, .jsonl)")
    parser.add_argument("--template", default="",
                        help="Se definido, gera template de relatório nesse arquivo")
    parser.add_argument("--idioma", choices=sorted(TEMPLATES), default="pt",
                        help="Idioma do template de relatório")
    args = parser.parse_args(argv)

    if args.regiao.strip().lower() == "all":
        regioes = list(TERMOS_IDENTIDADE)
    else:
        regioes = list(dict.fromkeys(r.strip().lower() for r in args.regiao.split(",") if r.strip()))
    invalidas = [r for r in regioes if r not in TERMOS_IDENTIDADE]
    if invalidas or not regioes:
        parser.error(f"região inválida: {', '.join(invalidas) or '(vazia)'}. "
                     f"Use 'all' ou: {', '.join(TERMOS_IDENTIDADE)}")

    if args.perfil.strip().lower() == "all":
        perfis = list(PERFIS)
    else:
        perfis = list(dict.fromkeys(p.strip().lower() for p in args.perfil.split(",") if p.strip()))
    if not perfis or any(p not in PERFIS for p in perfis):
        parser.error(f"perfil inválido: {args.perfil!r}. Use 'all' ou: {', '.join(PERFIS)}")

    exclude = [e.strip() for e in args.exclude.split(",") if e.strip()]
    orc = Orcamento(args.max_palavras, segura=args.contagem == "segura")

    puladas: list[str] = []
    try:
        base = montar_base(args.dominio, args.so_subdominios, exclude)
        dorks = gerar_dorks(
            args.dominio, regioes, so_subdominios=args.so_subdominios, exclude=exclude,
            perfis=perfis, orcamento=orc, expandir=args.expandir, sem_espaco=puladas,
        )
    except ValueError as erro:
        parser.error(str(erro))
    gasto_base = orc.custo(base)
    if not dorks:
        parser.error(f"nenhuma consulta cabe em {orc.limite} palavras: só a base gasta "
                     f"{gasto_base}. Reduza as exclusões ou rode por host.")

    if args.wildcard:
        print("[!] --wildcard não tem mais efeito: site:alvo.com já inclui os subdomínios. "
              "Para deixar o domínio raiz de fora, use --so-subdominios.", file=sys.stderr)
    if puladas:
        print(f"[!] A base gasta {gasto_base} das {orc.limite} palavras e estas categorias "
              f"não couberam: {', '.join(puladas)}. Reduza as exclusões ou rode por host "
              f"(--dominio www.alvo.com).", file=sys.stderr)
    elif gasto_base * 3 > orc.limite:
        print(f"[!] A base gasta {gasto_base} das {orc.limite} palavras: as consultas saem mais "
              f"fragmentadas. Menos exclusões ou rodar por host reduzem o total.", file=sys.stderr)

    por_nivel = {p: sum(d.prioridade == p for d in dorks) for p in ROTULO_PRIORIDADE}
    resumo = (f"Base: `{base}` · {len(dorks)} consultas "
              f"(P1: {por_nivel[1]}, P2: {por_nivel[2]}, P3: {por_nivel[3]}) · "
              f"até {orc.limite} palavras por consulta, contagem {args.contagem}")
    if puladas:
        resumo += f" · sem espaço para: {', '.join(puladas)}"
    titulo = f"{normalizar_alvo(args.dominio)[0]} ({', '.join(regioes) if len(regioes) <= 6 else f'{len(regioes)} regiões'})"
    escrever_dorks(dorks, Path(args.out), titulo, resumo)

    print(f"[+] Base: {base}")
    print(f"[+] Regiões: {', '.join(regioes)}")
    print(f"[+] Perfis: {', '.join(perfis)}")
    print(f"[+] Modo: {'expandido' if args.expandir else 'agrupado'} · contagem {args.contagem}")
    print(f"[+] {len(dorks)} dorks gerados → {args.out} "
          f"(P1: {por_nivel[1]}, P2: {por_nivel[2]}, P3: {por_nivel[3]})")

    if args.template:
        gerar_template(args.dominio, regioes, args.template, args.idioma)
    return 0


if __name__ == "__main__":
    sys.exit(main())
