"""Run the original logout HTTP ACK/timeout assertions in isolation when the
cloud host only has loopback. Substitute *only* the anonymous OS binding lookup
and fixture selection in a disposable copy. Product End/Term, POST, timeout,
non-repeat/no-probe assertions and destination restrictions remain unchanged.
This supplements, not replaces, the real NIC / Windows acceptance test."""
import os,pathlib, shutil,subprocess,tempfile
P=pathlib.Path
base=P(__file__).resolve().parents[1]/'source'/'EsurfingGo'
with tempfile.TemporaryDirectory() as d:
    path=P(d)/'core';shutil.copytree(base,path)
    p=path/'iface_nonwindows.go'
    s=p.read_text(); marker='func bindingFor(name string) (adapter, error) {'
    assert s.count(marker)==1
    p.write_text(s.replace(marker,marker+'\n if name=="lean-fixture" { return adapter{Name:name,Index:7,IP:"192.0.2.12",Gateway:"192.0.2.1"}, nil }'))
    t=path/'single9_test.go'
    s=t.read_text(); a=s.index('var nic adapter');b=s.index('for _, tc :=',a)
    t.write_text(s[:a]+'nic, _ := bindingFor("lean-fixture")\n\t'+s[b:])
    subprocess.run(['go','test','-race','-mod=readonly','-run','^TestSingle9End$','-count=1','-v','.'],cwd=path,env=dict(os.environ,GOPROXY="off"),check=True)
