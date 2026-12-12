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
            long now=0;
            var deadline=new ProgressDeadline(()=>now);
            for(int i=0;i<100000;i++){
                deadline.Observe("schedule","3600");
                now+=3600;
                Assert(deadline.Poll()==null,"premature restart");
                deadline.Observe("heartbeat","");
            }
            deadline.Observe("checking","");
            now+=135;Assert(deadline.Poll()=="check","late confirmation");
            now+=89;Assert(deadline.Poll()==null,"early escalation");
            deadline.Observe("heartbeat","");now++;
            Assert(deadline.Poll()==null,"heartbeat should cancel escalation");
            var nic=new Adapter{Name="wifi",IP="1",DNS="2",Gateway="3"};
            string key=nic.Binding;nic.DNS="4";Assert(key!=nic.Binding,"DNS rollover");
            key=nic.Binding;nic.Gateway="5";Assert(key!=nic.Binding,"gateway rollover");
            Console.WriteLine("PASS 100000 simulated intervals, recovery and adapter changes");
            Environment.SetEnvironmentVariable("CL_SIM","silent");
            using(var e=new AuthEngine(false,folder,null,()=>Interlocked.Read(ref now))){
                e.Start();e.Connect(new Settings{User="mock",Password="mock"});
                Wait(()=>e.Read().State=="online");
                int cycles=args.Contains("soak")?30:1;
                int requested;
                if(cycles>1&&int.TryParse(Environment.GetEnvironmentVariable("MOONLIGHT_CYCLES"),out requested)&&requested>0)
                    cycles=requested;
                var runtime=Stopwatch.StartNew();
                for(int i=1;i<=cycles;i++){
                    Interlocked.Add(ref now,4000);
                    Wait(()=>e.Read().State=="checking");
                    Interlocked.Add(ref now,91);
                    Wait(()=>e.Read().State=="online"&&e.Read().Recoveries==i);
                    Assert(e.Read().Drops==i,"recovery counter mismatch");
                    // Test-only checkpoints distinguish retained handles from deferred finalization.
                    if(cycles>1&&Environment.GetEnvironmentVariable("MOONLIGHT_NATURAL")!="1"&&(i==1||i%5==0)){GC.Collect();GC.WaitForPendingFinalizers();GC.Collect();}
                    if(cycles>1)using(var current=Process.GetCurrentProcess())
                        Console.WriteLine("SOAK,{0},{1},{2},{3},{4}",i,runtime.ElapsedMilliseconds,current.HandleCount,current.PrivateMemorySize64,current.Threads.Count);
                }
                e.Disconnect();Wait(()=>!e.Read().Running);
                Assert(!e.Read().Desired,"manual disconnect");
            }
            Console.WriteLine("PASS live but silent mock process restarted");
            int probes=0;
            using(var entered=new ManualResetEvent(false))
            using(var release=new ManualResetEvent(false))
            using(var e=new AuthEngine(false,folder,adapter=>{
                Interlocked.Increment(ref probes);
                entered.Set();release.WaitOne(5000);return "";
            })){
                var cfg=new Settings{Smart=true,User="mock",Password="mock"};
                e.Start();e.Connect(cfg);
                Assert(entered.WaitOne(5000),"slow probe");
                for(int i=0;i<100;i++)e.Connect(cfg);
                release.Set();Wait(()=>e.Read().State=="online");
                Assert(probes==1,"duplicate probes");
                e.Disconnect();
            }
            Console.WriteLine("PASS coalesced matching requests during probe");
            folder=Directory.CreateDirectory(Path.Combine(folder,"next")).FullName;
            string local=Path.Combine(folder,"settings.dat");
            File.WriteAllText(local,"damaged");
            Assert(!Store.TryClearMatching(local,"mock")&&File.ReadAllText(local)=="damaged","corrupt old settings");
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
