"""Compile the candidate's actual Journal export implementation and check bounded, refreshed, multi-source output. Temp directories only; .NET 8, no Windows UI."""
from pathlib import Path as P
import sys, subprocess as sp, json, tempfile
dot=P(sys.argv[1]).resolve()
s=(P(__file__).resolve().parents[1]/'source/V2.cs').read_text(encoding='utf-8-sig')
excerpt=s[s.index('    const int DetailMax'):s.index('\n}',s.index('    const int DetailMax'))]
code='using System;using System.Text;using System.IO;using System.Linq;\nclass Journal {static class Store {internal static string LocalRoot="gui";} static string Folder(bool b){return "service";}\n'+excerpt+r'''
 static void Check(bool v){if(!v)throw new Exception("export check failed");}
 static void Main(){Directory.CreateDirectory("service");Directory.CreateDirectory("gui");
 Check(Report(true)=="暂无历史记录");Gui(29,true,"click_accepted",0);
 File.WriteAllText("service/detail-service.log","2026-12-17 18:02:01.019 service command=connect trace=29 phase=actor_begin elapsed_ms=10\r\n");
 File.WriteAllText("service/settings.dat","secret");File.WriteAllText("gui/route.dat","secret");
 var r=Report(true);Check(r.Contains("click_accepted")&&r.Contains("actor_begin")&&!r.Contains("secret"));
 Gui(29,true,"displayed_public_not_owned",512);Check(Report(true).Contains("displayed_public_not_owned"));
 for(int i=0;i<7500;i++)Gui(50,false,"click_accepted",0);
 Check(new FileInfo("gui/detail-gui.log").Length<=DetailMax&&new FileInfo("gui/detail-gui.log.1").Length<=DetailMax);
 var line="2026-12-17 13:12:10.003  认证阶段 "+new string('测',185)+"\r\n";
 for(int i=1;i<=14;i++)File.WriteAllText("service/events-202612"+i.ToString("D2")+".txt",String.Concat(Enumerable.Repeat(line,350)));
 string e=Report(true);Check(Encoding.UTF8.GetByteCount(e)<=ExportMax&&e.IndexOf((char)0xfffd)<0&&e.EndsWith("\r\n"));
 Console.WriteLine("PASS export from GUI/service, refreshed read, no settings reads, rotation, UTF-8 boundary and 512 KiB bound");}
}'''
sdk=sorted((dot.parent/'sdk').glob('8.*'))[-1];refs=sorted((dot.parent/'packs/Microsoft.NETCore.App.Ref').glob('8.*'))[-1]/'ref/net8.0'
with tempfile.TemporaryDirectory() as d:
 p=P(d);(p/'Test.cs').write_text(code);sp.run([dot,sdk/'Roslyn/bincore/csc.dll','/nologo','/target:exe','/out:Test.dll',*('/r:'+str(x) for x in refs.glob('*.dll')),'Test.cs'],cwd=p,check=True)
 (p/'Test.runtimeconfig.json').write_text(json.dumps({'runtimeOptions':{'tfm':'net8.0','framework':{'name':'Microsoft.NETCore.App','version':'8.0.0'}}}));sp.run([dot,'Test.dll'],cwd=p,check=True,timeout=60)
