"""Offline design ablation: demonstrate why seemingly redundant handoff gates
are real by removing them one at a time in throwaway variants of the existing
handoff simulator. No Windows calls, no network, no credentials.
"""
from pathlib import Path
from tempfile import TemporaryDirectory
import subprocess, re, sys

root = Path(__file__).resolve().parents[1]
source = (root / 'source' / 'CampusLink.cs').read_text(encoding='utf-8-sig')
harness = root / 'validation' / 'handoff.py'
mutations = [
    ("one signal, no stage acknowledgement",
     "                if(WaitHandle.WaitAny(new WaitHandle[]{exited,prepared})!=1)return false;\n",
     "", "success"),
    ("one signal, no release acknowledgement",
     '                if(!released.WaitOne(45000))throw new IOException("便携模式未交接");\n',
     "", "success"),
    ("profile copied before old instance quiesces",
     "Store.Bootstrap(Portable(expectedVersion));", "Store.Bootstrap(s);", "pending"),
    ("observe SCM only through previous GUI hint",
     "resume && !ControlClient.HasLocal && Native.ServiceAbsent()",
     "resume && !ControlClient.HasLocal", "unknown-scm"),
    ("service logs in before old profile retirement",
     'service.Start(new[]{"await-ui"})', 'service.Start(Array.Empty<string>())', "success"),
    ("retire old profile ahead of service readiness",
     '            Store.RetirePortable(expectedVersion);\n', "", "success"),
]

def run(work, variant, case=None):
    (work / 'source' / 'CampusLink.cs').write_text(variant, encoding='utf-8')
    if case:
        prg = check.replace('      mode=m;local=true;', '      if(m!="' + case + '")continue;\n      mode=m;local=true;')
    else:
        prg = check
    (work / 'validation' / 'handoff.py').write_text(prg, encoding='utf-8')
    proc = subprocess.run([sys.executable, work/'validation'/'handoff.py', *sys.argv[1:]],
                          stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=35, text=True)
    return proc.returncode, proc.stdout

with TemporaryDirectory() as d:
    work = Path(d)
    (work / 'source').mkdir()
    (work / 'validation').mkdir()
    check = harness.read_text(encoding='utf-8')
    # Let the Process double distinguish service start with 'await-ui' vs auto.
    # Assert safety from values, not from a mandatory count of read operations.
    check = check.replace('&& reads==2', '&& reads>=1')
    check = check.replace('a[0]!="await-ui"', '(a.Length!=1||a[0]!="await-ui")')
    (work / 'validation' / 'handoff.py').write_text(check, encoding='utf-8')
    result, log = run(work, source)
    if result:
        raise RuntimeError(log)
    for name, before, after, expected in mutations:
        if before not in source:
            raise RuntimeError("Mutation no longer applies: " + name)
        variant = source.replace(before, after, 1)
        if name.startswith("retire old profile"):
            pivot = '                service.Start(new[]{"await-ui"})'
            variant = variant.replace(pivot, before + pivot, 1)
        code, log = run(work, variant, expected)
        if code == 0 or not re.search(r'failure: '+re.escape(expected)+r'\b', log):
            raise RuntimeError(name + "\n" + log)
        print("PASS ablation:", name, "-> rejected by", expected)
