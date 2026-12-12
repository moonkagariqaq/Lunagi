using System;
using System.Diagnostics;
using System.IO;
using System.Threading;
using System.Drawing;
using System.Windows.Forms;
using System.Linq;
internal sealed partial class MainWindow {
    static void Assert(bool ok,string why){if(!ok)throw new Exception(why);}
    static void Wait(Func<bool> condition){
        var t=Stopwatch.StartNew();while(!condition()){if(t.Elapsed.TotalSeconds>8)throw new Exception("timeout");Thread.Sleep(30);}
    }
    [STAThread] static int Main(string[] args){
        try{
            var smart=new Settings{Smart=true};var manual=new Settings{Smart=true,Portal="http://example.test/?wlanuserip=100.2.3.4"};
            Assert(!Router.Enabled(new Settings())&&Router.Enabled(smart)&&!Router.Enabled(manual),"mode priority");
            Assert(Router.Entry(manual,"100.2.3.5")==manual.Portal,"manual overwritten");
            var watch=new WanMonitor();Assert(!watch.Changed("a","b")&&!watch.Changed("a","")&&!watch.Changed("a","b")&&watch.Changed("a","b"),"double confirmation");
            if(args.Contains("wan")){
                var addr=Router.Read(Adapter.Pick(smart));
                Assert(addr!="","no gateway response");
                Console.WriteLine("WAN="+addr);
            }
            string folder=Directory.CreateDirectory(Path.Combine(Path.GetTempPath(),"LinkTests-"+Guid.NewGuid())).FullName;
            if(args.Contains("latency")){
                Environment.SetEnvironmentVariable("CL_SIM","late");
                for(int i=0;i<5;i++){
                    using(var engine=new AuthEngine(false,Path.Combine(folder,i.ToString()))){
                        engine.Start();Thread.Sleep(80);
                        var timer=Stopwatch.StartNew();
                        engine.Connect(new Settings{User="mock",Password="mock"});
                        while(engine.Read().State!="online"){
                            Assert(timer.ElapsedMilliseconds<5000,"mock latency timeout");
                            Thread.Sleep(2);
                        }
                        Console.WriteLine("Mock connect ms: "+timer.ElapsedMilliseconds);
                    }
                }
                return 0;
            }
            if(args.Contains("bench")){
                using(var engine=new AuthEngine(false,folder)){
                    var cfg=new Settings{User="mock",Password="mock"};
                    for(int i=0;i<100;i++)engine.Connect(cfg);
                    for(int round=0;round<5;round++){
                        var t=Stopwatch.StartNew();
                        for(int i=0;i<10000;i++)engine.Connect(cfg);
                        t.Stop();Console.WriteLine("10000 queued Connect calls (no worker): "+t.Elapsed.TotalMilliseconds+" ms");
                    }
                }
                return 0;
            }
            string local=Path.Combine(folder,"settings.dat");
            Store.WriteFile(local,new Settings{User="mock",Password="mock",Network="keep"});
            Store.ClearMatching(local,"other");
            Assert(Store.ReadFile(local).Password=="mock","unrelated account changed");
            Store.ClearMatching(local,"mock");
            var cleared=Store.ReadFile(local);
            Assert(cleared.User==""&&cleared.Password==""&&!cleared.Remember&&!cleared.Automatic&&cleared.Network=="keep","local forget");
            Console.WriteLine("PASS matching credential cleanup and unrelated account preservation");
            Environment.SetEnvironmentVariable("CL_SIM","switch");
            using(var entered=new ManualResetEvent(false))
            using(var release=new ManualResetEvent(false))
            using(var engine=new AuthEngine(false,folder,adapter=>{entered.Set();release.WaitOne(5000);return "";})){
                engine.Start();
                engine.Connect(new Settings{Smart=true,User="obsolete",Password="mock"});
                Assert(entered.WaitOne(5000),"probe did not start");
                engine.Disconnect();
                var latest=new Settings{User="latest",Password="mock"};
                for(int i=0;i<100;i++)engine.Connect(latest);
                latest.User="obsolete";
                release.Set();
                Wait(()=>engine.Read().State=="online");
                engine.Disconnect();
                Wait(()=>!engine.Read().Running);
                Assert(engine.Read().State=="idle","late response");
            }
            Console.WriteLine("PASS account switch during blocked probe and rapid connect");
            foreach(string mode in new[]{"timeout","external","late","reject","check"}){
                Environment.SetEnvironmentVariable("CL_SIM",mode);
                using(var e=new AuthEngine(false,folder)){
                    e.Start();e.Connect(new Settings{User="mock",Password="mock"});
                    switch(mode){
                        case "timeout": Wait(()=>!e.Read().Running&&e.Read().State=="waiting");Assert(e.Read().Desired,"retry disabled");break;
                        case "external":Wait(()=>e.Read().State=="external");break;
                        case "reject":Wait(()=>e.Read().State=="rejected"&&!e.Read().Desired);break;
                        case "check":Wait(()=>e.Read().State=="online");e.Check();Wait(()=>e.Read().Heartbeat>0);break;
                        default:Wait(()=>e.Read().State=="online");break;
                    }
                    e.Disconnect();Wait(()=>!e.Read().Running);Assert(e.Read().State=="idle","late message");
                    Console.WriteLine("PASS "+mode);
                }
            }
            Assert(Enumerable.Range(0,6).Select(AuthEngine.RetryDelay).SequenceEqual(new[]{5,15,30,60,300,300}),"retry");
            Assert(Route("http://example.test/?other=2",1,"100.2.3.4").Contains("wlanuserip=100.2.3.4"),"route");
            var journal=new Journal(false,folder);
            journal.Event("online");journal.Event("checking");journal.Event("online");Assert(journal.Today(false)==0,"false alarm");
            journal.Event("waiting");journal.Event("online");Assert(journal.Today(true)==1&&journal.Today(false)==1,"journal");
            string a=Path.Combine(folder,"a.exe"),b=Path.Combine(folder,"b.exe"),bak=Path.Combine(folder,"backup.exe");
            File.WriteAllText(a,"new");File.WriteAllText(b,"old");
            using(var locked=File.OpenRead(b)){
                var t=new Thread(()=>{Thread.Sleep(550);locked.Dispose();});t.Start();
                Updater.Swap(a,b,bak);t.Join();
            }
            Assert(File.ReadAllText(b)=="new","update");Updater.Swap(bak,b,null);Assert(File.ReadAllText(b)=="old","rollback");
            Console.WriteLine("PASS backoff, manual route, counters, locked file update and rollback");
            return 0;
        }catch(Exception e){Console.Error.WriteLine(e);return 1;}
    }
}
