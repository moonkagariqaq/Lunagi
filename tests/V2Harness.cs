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
