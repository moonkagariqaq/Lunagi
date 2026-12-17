"""Reproducible formatting-independent-of-version *method*: compare gofmt-formatted
trees, never rewrap or move statements to improve a count. Run from either checkout:
python source_cost.py BASE/source CANDIDATE/source
Go counts source lines with code tokens (including braces and raw literal lines), not
comments/blank lines. C# snapshots have compact historical formatting; report both
physical lines and identical code-line method, not C#/Go equivalence."""
from pathlib import Path
import argparse, re, json
parser=argparse.ArgumentParser()
parser.add_argument("base",type=Path);parser.add_argument("candidate",type=Path)
args=parser.parse_args()
# Conservative envelope: counts whole files even when they include protocol glue or
# serialization; moving code between these files does not change the result.
core = set("engine.go link.go exit_monitor.go main.go admission.go client.go session.go states.go timing.go network/portal.go".split())
def inventory(root):
    return {str(p.relative_to(root)):p for p in root.rglob("*") if p.is_file() and p.suffix in (".go",".cs") and not p.name.endswith("_test.go") and p.name!="MakeIcon.cs"}
base,can=map(inventory,(args.base,args.candidate))
files=sorted(set(base)|set(can))
# Neutralize the common falsification: charge *all new production files* against
# the scheduling envelope, even if introduced outside EsurfingGo.
field={n for n in files if n.removeprefix("EsurfingGo/") in core or n not in base}
# Common lexical counter: ignore comment bytes; protect literal strings, Go raw
# literals, C# verbatim strings, and XML stored inside literals.
token=re.compile(r'//[^\n]*|/\*[\s\S]*?\*/|@"(?:""|[^"])*"|"(?:\\.|[^"\\\n])*"|\x27(?:\\.|[^\x27\\\n])*\x27|`[^`]*`')
def metrics(path):
    if not path:return dict(physical=0,code=0)
    s=path.read_text(encoding="utf-8-sig")
    def keep(m):
        v=m.group()
        return ('\n'*v.count('\n')) if v.startswith(('//','/*')) else v
    code=token.sub(keep,s)
    return dict(physical=len(s.splitlines()),code=sum(bool(x.strip()) for x in code.splitlines()))
def totals(group):
    out={}
    for label,items in [('base',base),('candidate',can)]:
        a=[metrics(items.get(p)) for p in group]
        out[label]={k:sum(x[k] for x in a) for k in ('physical','code')}
        out[label]['files']=sum(p in items for p in group)
    out['code_reduced_pct']=round((1-out['candidate']['code']/out['base']['code'])*100,2) if out['base']['code'] else 0
    return out
groups={'owner_engine':{'EsurfingGo/engine.go'}, 'scheduling_and_session_envelope':field, 'inclusive_envelope_with_shared_parsers':field|{'EsurfingGo/network/connectivity.go','EsurfingGo/network/legacy_http.go'}, 'all_runtime_source':files, 'wpf_and_installer':[p for p in files if p.endswith('.cs')], 'windows_service':{'EsurfingGo/service_windows.go'}}
print(json.dumps({'scope':sorted(field),'totals':{g:totals(names) for g,names in groups.items()},'changed_files':{p:[metrics(base.get(p))['code'],metrics(can.get(p))['code']] for p in files if metrics(base.get(p))['code']!=metrics(can.get(p))['code']}},ensure_ascii=False,indent=2))
