using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.IO.Pipes;
using System.Linq;
using System.Net.NetworkInformation;
using System.Net.Sockets;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Security.AccessControl;
using System.Security.Cryptography;
using System.Security.Principal;
using System.ServiceProcess;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows.Forms;
using Microsoft.Win32;

[assembly: AssemblyProduct("Lunagi")] [assembly: AssemblyTitle("Lunagi · First Moon")]
[assembly: AssemblyVersion("3.1.1.0")]
[assembly: AssemblyFileVersion("3.1.1.0")]
// UI, settings, Windows service and authentication supervision are separate.
internal static class App {
    internal const string ServiceName="CampusLinkAuto", PipeName="CampusLink.Control.v2";
    internal static readonly string Root=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData),"CampusLink");
    internal static readonly string Bin=Path.Combine(Root,"bin"), Data=Path.Combine(Root,"data");
    internal static readonly JavaScriptSerializer Json=new JavaScriptSerializer();
    [STAThread] static void Main(string[] args) {
        if(args.Length>0 && args[0]=="--service") {ServiceBase.Run(new CampusService());return;}
        if(args.Length==2 && args[0]=="--install-auto") {try {Installer.Install(args[1]);Environment.ExitCode=0;}catch(Exception e){Environment.ExitCode=1;MessageBox.Show("后台安装未完成："+e.Message,"校园连接");}return;}
        if(args.Length==1 && args[0]=="--remove-auto") {try {Installer.Remove();Environment.ExitCode=0;}catch {Environment.ExitCode=1;MessageBox.Show("无法移除后台服务，请以管理员身份执行。","校园连接");}return;}
        if(args.Length==1 && args[0]=="--self-test") {SelfTest();return;}
        if(args.Length==1 && args[0]=="--deploy"){Environment.ExitCode=Updater.Run(false);return;}
        if(args.Length==1 && args[0]=="--update"){Environment.ExitCode=Updater.Run();return;}
#if PREVIEW
        if(args.Length==2&&args[0]=="--preview"){MainWindow.Preview(args[1]);return;}
#endif
        Settings incoming=null;
        if(args.Length==1 && args[0]=="--configure-stdin") {incoming=Json.Deserialize<Settings>(Console.ReadLine());}
        bool created;
        using(var mutex=new Mutex(true,"Local\\Lunagi.UI.v31."+WindowsIdentity.GetCurrent().User.Value,out created)) {
            if(!created){MessageBox.Show("校园连接已在运行，请双击托盘图标。要更换版本，请先从托盘退出旧界面。");return;}
            Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
            var app=new System.Windows.Application{ShutdownMode=System.Windows.ShutdownMode.OnExplicitShutdown};
            if(args.Length==0&&!MainWindow.Welcome()){app.Shutdown();return;}
            var window=new MainWindow(incoming);
            app.MainWindow=window;
            app.ShutdownMode=System.Windows.ShutdownMode.OnMainWindowClose;
            app.Run(window);
        }
    }
    internal static bool Installed {get {try {return ServiceController.GetServices().Any(s=>s.ServiceName==ServiceName);}catch{return false;}}}
    internal static string ExtractCore(string directory) {
        Directory.CreateDirectory(directory);
        string path=Path.Combine(directory,"campus-core.exe");
        using(var src=Assembly.GetExecutingAssembly().GetManifestResourceStream("campus-core")){
            if(src==null)throw new IOException("认证模块缺失");
            if(File.Exists(path)){
                using(var sha=SHA256.Create())
                using(var file=File.OpenRead(path)){
                    if(file.Length==src.Length&&sha.ComputeHash(src).SequenceEqual(sha.ComputeHash(file)))return path;
                }
                src.Position=0;
            }
            string temp=path+"."+Guid.NewGuid().ToString("N")+".tmp";
            try{
                using(var output=new FileStream(temp,FileMode.CreateNew,FileAccess.Write,FileShare.None))src.CopyTo(output);
                if(File.Exists(path))File.Replace(temp,path,null);else File.Move(temp,path);
            }finally{if(File.Exists(temp))File.Delete(temp);}
        }
        return path;
    }
    internal static async Task<bool> InstallFromUI(Settings settings) {
        string folder=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"CampusLink");Directory.CreateDirectory(folder);
        string bootstrap=Path.Combine(folder,"setup-"+Guid.NewGuid().ToString("N")+".dat");
        settings.OwnerSid=WindowsIdentity.GetCurrent().User.Value;
        File.WriteAllBytes(bootstrap,ProtectedData.Protect(Encoding.UTF8.GetBytes(Json.Serialize(settings)),null,DataProtectionScope.CurrentUser));
        try {
            var p=Process.Start(new ProcessStartInfo(Assembly.GetExecutingAssembly().Location,"--install-auto \""+bootstrap+"\""){UseShellExecute=true,Verb="runas",WindowStyle=ProcessWindowStyle.Hidden});
            await Task.Run(()=>p.WaitForExit());int code=p.ExitCode;p.Dispose();return code==0;
        }catch(Win32Exception){return false;}finally{if(File.Exists(bootstrap))File.Delete(bootstrap);}
    }
    static void SelfTest() {
        var s=new Settings {User="unit-test-user",Password="not-a-real-password",Remember=true};
        byte[] encrypted=ProtectedData.Protect(Encoding.UTF8.GetBytes(Json.Serialize(s)),null,DataProtectionScope.CurrentUser);
        if(Encoding.UTF8.GetString(encrypted).Contains(s.Password))throw new Exception("Plaintext credential leak");
        var restored=Json.Deserialize<Settings>(Encoding.UTF8.GetString(ProtectedData.Unprotect(encrypted,null,DataProtectionScope.CurrentUser)));
        if(restored.Password!=s.Password)throw new Exception("Credential round trip failed");
        if(Adapter.Pick(new Settings())==null)throw new Exception("No physical adapter available");
        Console.WriteLine("DPAPI round trip and automatic physical adapter selection: PASS");
    }
}

internal sealed class Settings {
    public string User="",Password="",Network="",Portal="http://121.8.177.212:7001/index.cgi",OwnerSid="";
    public bool Smart=false,AutoPortalIP=false;
    public bool Remember=true,Automatic=true;
    // Fields are strings or value types. Keep session copies independent of UI edits.
    internal Settings Copy(){return (Settings)MemberwiseClone();}
}
internal static class Store {
    static string LocalFile {get{return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"CampusLink","settings.dat");}}
    internal static string MachineFile {get{return Path.Combine(App.Data,"settings.dat");}}
    internal static Settings Read(bool machineOnly=false) {
        string path=machineOnly||File.Exists(MachineFile)?MachineFile:LocalFile;
        return ReadFile(path);
    }
    internal static Settings ReadFile(string path){
        if(!File.Exists(path))return new Settings{Smart=true,Automatic=false,Remember=false};
        byte[] bytes=File.ReadAllBytes(path);
        var scope=path==MachineFile?DataProtectionScope.LocalMachine:DataProtectionScope.CurrentUser;
        var result=App.Json.Deserialize<Settings>(Encoding.UTF8.GetString(ProtectedData.Unprotect(bytes,null,scope)));
        return result??new Settings();
    }
    internal static void Save(Settings settings,bool machine=false) {
        string path=machine||File.Exists(MachineFile)?MachineFile:LocalFile;
        WriteFile(path,settings);
    }
    internal static bool Forget(Settings cleared,string user){
        bool machine=File.Exists(MachineFile);
        Save(cleared,machine);
        return !machine||TryClearMatching(LocalFile,user);
    }
    internal static bool TryClearMatching(string path,string user){
        try{ClearMatching(path,user);return true;}
        catch{return false;}
    }
    internal static void ClearMatching(string path,string user){
        if(string.IsNullOrEmpty(user)||!File.Exists(path))return;
        var old=ReadFile(path);
        if(old.User!=user)return;
        old.Remember=false;
        WriteFile(path,old);
    }
    internal static void WriteFile(string path,Settings settings){
        Directory.CreateDirectory(Path.GetDirectoryName(path));
        var copy=new Settings {User=settings.Remember?settings.User:"",Password=settings.Remember?settings.Password:"",Remember=settings.Remember,Automatic=settings.Automatic&&settings.Remember,Network=settings.Network,Smart=settings.Smart,AutoPortalIP=settings.AutoPortalIP,Portal=settings.Portal,OwnerSid=settings.OwnerSid};
        byte[] encrypted=ProtectedData.Protect(Encoding.UTF8.GetBytes(App.Json.Serialize(copy)),null,path==MachineFile?DataProtectionScope.LocalMachine:DataProtectionScope.CurrentUser);
        string temp=path+"."+Guid.NewGuid().ToString("N")+".tmp";
        try{
            File.WriteAllBytes(temp,encrypted);
            if(File.Exists(path))File.Replace(temp,path,null);else File.Move(temp,path);
        }finally{if(File.Exists(temp))File.Delete(temp);}
    }
}
internal sealed class Adapter {
    public string Name,IP,DNS,Gateway;
    internal string Binding {get{return Name+"|"+IP+"|"+Gateway+"|"+DNS;}}
    public override string ToString(){return Name+" · "+IP;}
    internal static List<Adapter> List() {
        var result=new List<Adapter>();
        foreach(var n in NetworkInterface.GetAllNetworkInterfaces()) {
            if(n.OperationalStatus!=OperationalStatus.Up||n.NetworkInterfaceType==NetworkInterfaceType.Loopback||n.NetworkInterfaceType==NetworkInterfaceType.Tunnel)continue;
            string description=(n.Name+" "+n.Description).ToLowerInvariant();
            if(new[]{"wintun","mihomo","clash","wi-fi direct","virtual","虚拟","meta","tap-windows"}.Any(description.Contains))continue;
            var p=n.GetIPProperties();var ip=p.UnicastAddresses.FirstOrDefault(a=>a.Address.AddressFamily==AddressFamily.InterNetwork&&!a.Address.ToString().StartsWith("169.254."));if(ip==null)continue;
            var dns=p.DnsAddresses.FirstOrDefault(a=>a.AddressFamily==AddressFamily.InterNetwork);
            var gw=p.GatewayAddresses.FirstOrDefault(g=>g.Address.AddressFamily==AddressFamily.InterNetwork);
            result.Add(new Adapter{Gateway=gw==null?"":gw.Address.ToString(),Name=n.Name,IP=ip.Address.ToString(),DNS=dns==null?"202.96.128.86":dns.ToString()});
        }
        return result;
    }
    internal static Adapter Pick(Settings s) {
        var list=List();if(s.Network.Length>0)return list.FirstOrDefault(n=>n.Name==s.Network);
        return list.FirstOrDefault(n=>n.IP.StartsWith("100.2."))??list.FirstOrDefault();
    }
}
internal sealed class Snapshot {
    public bool Running,Desired,Installed; public long Since,Heartbeat; public int Drops,Recoveries; public string Version="";
    public string State="idle",Message="尚未连接",Network="";
    public long Requests,CoreStarts,Restarts,DiscardedStarts,LoginAttempts;
    public string[] Logs=new string[0];
}
// Driven by the core's advertised interval, never by wall clock or UI polling.
internal sealed class ProgressDeadline {
    readonly Func<long> now;
    long deadline,lastPoll,lease,sequence;
    bool confirming;
    // Only a sequenced session-loop wait arms the short deadline.
    internal bool ObserveLoop(string kind,string text){
        long id;
        if(!long.TryParse(text,out id)||id<=sequence)return false;
        sequence=id;
        lease=kind=="idle"?now()+16:0;
        confirming=false;
        return true;
    }
    bool probing;
    readonly int grace,confirm;
    internal ProgressDeadline(Func<long> clock,int grace=120,int confirm=90){
        now=clock;this.grace=grace;this.confirm=confirm;Progress(120);
    }
    internal void Progress(int seconds){
        deadline=now()+seconds+grace;
        probing=false;
    }
    internal void Observe(string type,string text){
        int seconds;
        if(type=="schedule"&&int.TryParse(text,out seconds)&&seconds>=1&&seconds<=3600)Progress(seconds);
        else if(type=="online"||type=="heartbeat")Progress(3600); // older cores may omit schedule
        else if(type=="checking")Progress(15);
        else if(type=="external")Progress(10);
    }
    internal string Poll(){
        long current=now();
        if(lease!=0){
            // A suspended supervisor has no evidence the child could run.
            if(current-lastPoll>8){lease=current+16;confirming=false;}
            lastPoll=current;
            if(current>=lease){
                if(confirming)return "stalled";
                confirming=true;lease=current+4;return "suspect";
            }
        }else lastPoll=current;
        if(current<deadline)return null;
        if(probing)return "restart";
        probing=true;deadline=now()+confirm;return "check";
    }
}
internal sealed class AuthEngine : IDisposable {
    readonly Journal history; volatile bool check; int failures; string bound="";
    readonly object gate=new object();readonly List<string> logs=new List<string>();
    readonly bool machine;readonly string corePath;
    volatile bool quit,desired,restart;Process process;StreamWriter input;Thread worker;Settings sessionSettings,activeSettings;readonly IntPtr job;
    string state="idle",message="尚未连接",network="";
    readonly Func<long> clock;
    readonly Func<Adapter,string> readWan;
    internal AuthEngine(bool serviceMode,string testDirectory=null,Func<Adapter,string> readWan=null,Func<long> clock=null) {
        this.clock=clock??(()=>Stopwatch.GetTimestamp()/Stopwatch.Frequency);
        this.readWan=readWan??Router.Read;
        machine=serviceMode;history=new Journal(machine,testDirectory);
        job=ChildJob.Create();
        corePath=serviceMode?Path.Combine(App.Bin,"campus-core.exe"):App.ExtractCore(Path.Combine(Path.GetTempPath(),"CampusLink-v2",Assembly.GetExecutingAssembly().ManifestModule.ModuleVersionId.ToString()));
    }
    internal void Start() {desired=machine&&Store.Read(true).Automatic;worker=new Thread(Loop){IsBackground=true};worker.Start();}
    int revision;
    long requests,starts,restarts,discarded,loginAttempts;
    bool launched;
    internal void Connect(Settings settings=null){
        lock(gate){
            requests++;
            bool wasDesired=desired;
            var prior=sessionSettings??activeSettings;
            bool changed=settings!=null&&(prior==null||settings.User!=prior.User||settings.Password!=prior.Password||settings.Network!=prior.Network||settings.Portal!=prior.Portal||settings.AutoPortalIP!=prior.AutoPortalIP||settings.Smart!=prior.Smart);
            if(settings!=null)sessionSettings=settings.Copy();
            if(changed||!wasDesired){revision++;launched=false;}
            desired=true;failures=0;check=true;
            if(process!=null&&(!wasDesired||changed))restart=true;
            Monitor.PulseAll(gate);
        }
    }
    internal void Check(){lock(gate){if(desired){check=true;Monitor.PulseAll(gate);}}}
    internal void Disconnect(){lock(gate){revision++;desired=false;check=false;Monitor.PulseAll(gate);SignalStop();Set("idle","已断开");}}
    internal Snapshot Read(){lock(gate)return new Snapshot {Requests=requests,CoreStarts=starts,Restarts=restarts,DiscardedStarts=discarded,LoginAttempts=loginAttempts,Version="2.1.1",Since=history.Since,Heartbeat=history.Beat,Drops=history.Today(false),Recoveries=history.Today(true),Running=process!=null,Desired=desired,Installed=machine,State=state,Message=message,Network=network,Logs=logs.ToArray()};}
    void Set(string kind,string text){lock(gate){if(!desired&&kind!="idle"&&kind!="rejected")return;history.Event(kind);state=kind;message=text;if(logs.Count==0||!logs[logs.Count-1].EndsWith(text)){logs.Add(DateTime.Now.ToString("HH:mm:ss")+"  "+text);if(logs.Count>120)logs.RemoveAt(0);}}}
    void SignalStop(){lock(gate){try{if(input!=null)input.WriteLine("{\"action\":\"stop\"}");}catch{}}}
    void Loop() {
        while(!quit) {
            Settings s;Adapter adapter;int attempt;
            lock(gate){
                while(!desired&&!quit)Monitor.Wait(gate);
                if(quit)return;
                attempt=revision;s=sessionSettings;restart=false;check=false;
            }
            try{s=s??Store.Read(machine);adapter=Adapter.Pick(s);}
            catch{lock(gate){if(attempt!=revision)continue;Set("error","读取本机配置失败");}Pause(10);continue;}
            lock(gate){
                if(attempt!=revision||quit){discarded++;continue;}
                if(string.IsNullOrEmpty(s.User)||string.IsNullOrEmpty(s.Password)){desired=false;Set("idle","请先保存账号和密码");continue;}
            }
            if(adapter==null){Set("waiting","等待校园网网卡就绪…");Pause(2);continue;}
            bound=adapter.Binding;bool loginRejected=false;
            Process p=null;
            try {
                Set("connecting","正在连接校园网…");lock(gate)network=adapter.Name;
                bool autoRoute=Router.Enabled(s);
                string wan=autoRoute?readWan(adapter):"";
                var monitor=new WanMonitor();var refresh=Stopwatch.StartNew();
                if(autoRoute)Set("connecting",wan!=""?"已识别路由器，正在连接…":"正在确认连接方式…");
                var progress=new ProgressDeadline(clock);
                bool stalled=false,localWarning=false;
                p=new Process {StartInfo=new ProcessStartInfo(corePath) {UseShellExecute=false,CreateNoWindow=true,RedirectStandardInput=true,RedirectStandardOutput=true,RedirectStandardError=true,StandardOutputEncoding=Encoding.UTF8,StandardErrorEncoding=Encoding.UTF8}};
                p.OutputDataReceived+=delegate(object sender,DataReceivedEventArgs e){if(e.Data==null)return;try{lock(gate){if(!desired||quit||restart||process!=p||attempt!=revision)return;
                    var item=new JavaScriptSerializer().Deserialize<Dictionary<string,string>>(e.Data);string type=item["type"],text=item["message"];
                    if(type=="login_attempt"){loginAttempts++;return;}
                    if(type=="idle"||type=="busy"){
                        if(progress.ObserveLoop(type,text)&&localWarning){
                            localWarning=false;
                            if(state=="checking")Set("online","已连接校园网");
                        }
                        return;
                    }
                    progress.Observe(type,text);
                    if(type=="online"||type=="heartbeat"){
                        failures=0;if(type=="heartbeat")history.Beat=DateTime.UtcNow.Ticks;
                        if(type=="online")history.Remember(s);
                        Set("online","已连接校园网");
                    }
                    else if(type=="external")Set("external","网络已通 · 本机未认证");
                    else if(type=="rejected"){loginRejected=true;Set("rejected",text);}
                    else if(type=="checking")Set("checking",text);
                    else if(type=="reconnecting")Set("waiting",text);
                    else if(type=="error"){Set("error",text);}
                    else if(type=="status"&&state!="online")Set("connecting",text);
                }}catch{}};
                p.ErrorDataReceived+=delegate(object sender,DataReceivedEventArgs e){lock(gate){if(process==p&&attempt==revision&&e.Data!=null&&desired&&!quit&&!restart)Set("error","认证模块异常，稍后重试");}};
                lock(gate){
                    if(!desired||quit||attempt!=revision){discarded++;continue;}
                    p.Start();ChildJob.Assign(job,p.Handle);
                    starts++;if(launched)restarts++;launched=true;
                    process=p;activeSettings=s;input=new StreamWriter(p.StandardInput.BaseStream,new UTF8Encoding(false),1024,false){AutoFlush=true};
                    input.WriteLine(new JavaScriptSerializer().Serialize(new Dictionary<string,object>{{"action","start"},{"user",s.User},{"password",s.Password},{"interface",adapter.Name},{"dns",adapter.DNS},{"portal",Router.Entry(s,wan)},{"autoPortalIP",s.AutoPortalIP||s.Smart},{"direct",!s.AutoPortalIP}}));}
                p.BeginOutputReadLine();p.BeginErrorReadLine();
                int polls=0;
                while(!p.WaitForExit(500)){
                    lock(gate){
                        if(desired&&!quit&&!restart&&!loginRejected&&attempt==revision){
                            var action=progress.Poll();
                            if(action=="suspect"&&state=="online"){
                                localWarning=true;Set("checking","正在确认本地认证模块响应");
                            }
                            if(action=="stalled"){
                                stalled=true;restart=true;Set("waiting","本地认证模块停止响应，正在恢复");
                            }
                            if(action=="check"){check=true;Set("checking","认证模块响应超时，正在复查");}
                            if(action=="restart"){restart=true;Set("waiting","复查超时，正在重启认证模块");}
                        }
                    }
                    if(desired&&!quit&&!restart&&(check||++polls>=10)){
                        bool force=check;check=false;polls=0;
                        var current=Adapter.Pick(s);
                        if(current==null||current.Binding!=bound) restart=true;
                        else if(force)lock(gate){if(desired)input.WriteLine("{\"action\":\"check\"}");}
                    }
                    if(autoRoute&&!quit&&desired&&!restart&&refresh.Elapsed.TotalSeconds>=60){
                        string fresh=readWan(adapter);
                        if(fresh!=""&&fresh!=wan){
                            monitor.Changed(wan,fresh);Thread.Sleep(1000);
                            if(desired&&!quit&&monitor.Changed(wan,readWan(adapter)))restart=true;
                        }
                        refresh.Restart();
                    }
                    if(quit||!desired||restart){SignalStop();if(!p.WaitForExit(stalled?4000:25000))p.Kill();break;}}
                p.WaitForExit();
            }catch{lock(gate)if(desired&&!quit)Set("error","连接暂不可用，正在等待网络恢复");}
            finally {
                StreamWriter writer;
                lock(gate){
                    writer=input;process=null;input=null;activeSettings=null;
                }
                try{if(p!=null&&!p.HasExited)p.Kill();}catch{}
                try{if(writer!=null)writer.Dispose();}catch(IOException){}
                if(p!=null)p.Dispose();
            }
            int delay=0;
            lock(gate){
                if(attempt!=revision)continue;
                if(loginRejected&&desired){desired=false;Set("rejected","登录被拒绝，请检查账号、出口地址和旧会话");}
                if(desired&&!quit){
                    delay=restart?1:RetryDelay(failures); failures=Math.Min(4,failures+1);
                    Set("waiting",(state=="error"?message:"连接中断")+" · "+delay+" 秒后重试");
                }
            }
            if(delay>0){
                for(int i=0;i<delay&&!quit&&desired&&!check;i++){
                    Pause(1);
                    if(i%3==2)try{var fresh=Adapter.Pick(s);if(fresh==null||fresh.Binding!=bound)break;}catch{}
                }
            }
        }
    }
    internal static int RetryDelay(int index){return new[]{5,15,30,60,300}[Math.Min(4,index)];}
    void Pause(int seconds){lock(gate){if(!quit&&desired&&!check)Monitor.Wait(gate,seconds*1000);}}
    public void Dispose(){lock(gate){quit=true;desired=false;sessionSettings=null;Monitor.PulseAll(gate);SignalStop();}if(worker!=null&&!worker.Join(30000)){lock(gate){try{if(process!=null)process.Kill();}catch{}}}ChildJob.Close(job);}
}

internal sealed class CampusService : ServiceBase {
    AuthEngine engine;Thread server;volatile bool quit;
    public CampusService(){ServiceName=App.ServiceName;CanStop=true;CanShutdown=true;CanHandlePowerEvent=true;AutoLog=false;}
    protected override void OnStart(string[] args){engine=new AuthEngine(true);engine.Start();server=new Thread(Serve){IsBackground=true};server.Start();}
    void Serve() {
        string owner=File.ReadAllText(Path.Combine(App.Bin,"owner.sid")).Trim();
        while(!quit) {
            try {
                var security=new PipeSecurity();security.SetAccessRuleProtection(true,false);
                foreach(var sid in new[]{"S-1-5-19","S-1-5-18","S-1-5-32-544"})security.AddAccessRule(new PipeAccessRule(new SecurityIdentifier(sid),PipeAccessRights.FullControl,AccessControlType.Allow));
                security.AddAccessRule(new PipeAccessRule(new SecurityIdentifier(owner),PipeAccessRights.ReadWrite,AccessControlType.Allow));
                using(var pipe=new NamedPipeServerStream(App.PipeName,PipeDirection.InOut,1,PipeTransmissionMode.Byte,PipeOptions.Asynchronous,65536,65536,security)) {
                    var connection=pipe.BeginWaitForConnection(null,null);
                    using(var ready=connection.AsyncWaitHandle){while(!quit&&!ready.WaitOne(250)){}if(quit)break;pipe.EndWaitForConnection(connection);}
                    using(var reader=new StreamReader(pipe,new UTF8Encoding(false),false,4096,true))
                    using(var writer=new StreamWriter(pipe,new UTF8Encoding(false),4096,true){AutoFlush=true}) {
                        var read=reader.ReadLineAsync();if(!read.Wait(3000))continue;string command=read.Result;
                        if(command!=null&&command.StartsWith("{")){var request=new JavaScriptSerializer().Deserialize<ConnectRequest>(command);if(request.Action=="connect")engine.Connect(request.Settings);}
                        else if(command=="check")engine.Check();else if(command=="connect")engine.Connect();else if(command=="disconnect")engine.Disconnect();
                        writer.WriteLine(new JavaScriptSerializer().Serialize(engine.Read()));
                    }
                }
            }catch{if(!quit)Thread.Sleep(500);}
        }
    }
    protected override void OnStop(){RequestAdditionalTime(35000);quit=true;if(engine!=null)engine.Dispose();if(server!=null)server.Join(2000);}
    protected override bool OnPowerEvent(PowerBroadcastStatus status){
        if(engine!=null&&(status==PowerBroadcastStatus.ResumeAutomatic||status==PowerBroadcastStatus.ResumeSuspend))engine.Check();
        return true;
    }
    protected override void OnShutdown(){OnStop();}
}
internal static class ChildJob {
    [DllImport("kernel32.dll",CharSet=CharSet.Unicode)]static extern IntPtr CreateJobObject(IntPtr security,string name);
    [DllImport("kernel32.dll")]static extern bool SetInformationJobObject(IntPtr job,int kind,IntPtr information,uint length);
    [DllImport("kernel32.dll")]static extern bool AssignProcessToJobObject(IntPtr job,IntPtr process);
    [DllImport("kernel32.dll")]static extern bool CloseHandle(IntPtr handle);
    internal static IntPtr Create(){var handle=CreateJobObject(IntPtr.Zero,null);if(handle==IntPtr.Zero)return handle;int size=IntPtr.Size==8?144:112;var data=Marshal.AllocHGlobal(size);try{for(int i=0;i<size;i++)Marshal.WriteByte(data,i,0);Marshal.WriteInt32(data,16,0x2000);if(!SetInformationJobObject(handle,9,data,(uint)size)){CloseHandle(handle);return IntPtr.Zero;}return handle;}finally{Marshal.FreeHGlobal(data);}}
    internal static void Assign(IntPtr job,IntPtr process){if(job!=IntPtr.Zero)AssignProcessToJobObject(job,process);}
    internal static void Close(IntPtr job){if(job!=IntPtr.Zero)CloseHandle(job);}
}
internal static class ControlClient {
    internal static Snapshot Send(string action,Settings settings=null) {
        using(var pipe=new NamedPipeClientStream(".",App.PipeName,PipeDirection.InOut,PipeOptions.None)) {
            pipe.Connect(1200);
            using(var writer=new StreamWriter(pipe,new UTF8Encoding(false),4096,true){AutoFlush=true})
            using(var reader=new StreamReader(pipe,new UTF8Encoding(false),false,4096,true)) {writer.WriteLine(settings==null?action:new JavaScriptSerializer().Serialize(new ConnectRequest{Action=action,Settings=settings}));var read=reader.ReadLineAsync();if(!read.Wait(2000))throw new System.TimeoutException();return new JavaScriptSerializer().Deserialize<Snapshot>(read.Result);}
        }
    }
}
internal sealed class ConnectRequest {public string Action;public Settings Settings;}

internal static class Installer {
    internal static void Install(string bootstrap) {
        var s=App.Json.Deserialize<Settings>(Encoding.UTF8.GetString(ProtectedData.Unprotect(File.ReadAllBytes(bootstrap),null,DataProtectionScope.CurrentUser)));
        if(s.OwnerSid!=WindowsIdentity.GetCurrent().User.Value)throw new InvalidOperationException("请使用当前账号的管理员权限确认");
        StopOwn();
        SecureDirectory(App.Root,s.OwnerSid,false);SecureDirectory(App.Bin,s.OwnerSid,false);SecureDirectory(App.Data,s.OwnerSid,true);SecureJournal(s.OwnerSid);
        string exe=Path.Combine(App.Bin,"CampusLink.exe");File.Copy(Assembly.GetExecutingAssembly().Location,exe,true);App.ExtractCore(App.Bin);
        File.WriteAllText(Path.Combine(App.Bin,"owner.sid"),s.OwnerSid,Encoding.ASCII);
        int previous=2;string rollback=Path.Combine(App.Bin,"original-service-start.txt");
        if(File.Exists(rollback))Int32.TryParse(File.ReadAllText(rollback),out previous);
        else {using(var key=Registry.LocalMachine.OpenSubKey("SYSTEM\\CurrentControlSet\\Services\\ESurfingSvr")){if(key!=null)previous=Convert.ToInt32(key.GetValue("Start",2));}File.WriteAllText(rollback,previous.ToString());}
        Store.Save(s,true);
        try {
            foreach(var p in Process.GetProcessesByName("ESurfingClient")){try{p.Kill();p.WaitForExit(3000);}catch{}p.Dispose();}
            try{using(var old=new ServiceController("ESurfingSvr")){if(old.Status!=ServiceControllerStatus.Stopped){old.Stop();old.WaitForStatus(ServiceControllerStatus.Stopped,TimeSpan.FromSeconds(20));}}}catch{}
            Native.SetStartup("ESurfingSvr",3);
            Native.Install(exe);
            using(var service=new ServiceController(App.ServiceName)){service.Start();service.WaitForStatus(ServiceControllerStatus.Running,TimeSpan.FromSeconds(20));}
        }catch{Native.SetStartup("ESurfingSvr",(uint)previous);throw;}
    }
    internal static void SecureJournal(string owner){
        string dir=Journal.Folder(true);
        SecureDirectory(dir,owner,false,true);
    }
    internal static void SecureDirectory(string path,string owner,bool writable,bool journal=false) {
        Directory.CreateDirectory(path);var acl=new DirectorySecurity();acl.SetAccessRuleProtection(true,false);
        var inherit=InheritanceFlags.ContainerInherit|InheritanceFlags.ObjectInherit;
        foreach(var sid in new[]{"S-1-5-18","S-1-5-32-544"})acl.AddAccessRule(new FileSystemAccessRule(new SecurityIdentifier(sid),FileSystemRights.FullControl,inherit,PropagationFlags.None,AccessControlType.Allow));
        acl.AddAccessRule(new FileSystemAccessRule(new SecurityIdentifier("S-1-5-19"),journal?FileSystemRights.Modify:FileSystemRights.ReadAndExecute,inherit,PropagationFlags.None,AccessControlType.Allow));
        acl.AddAccessRule(new FileSystemAccessRule(new SecurityIdentifier(owner),writable?FileSystemRights.Modify:FileSystemRights.ReadAndExecute,inherit,PropagationFlags.None,AccessControlType.Allow));
        new DirectoryInfo(path).SetAccessControl(acl);
    }
    static void StopOwn(){try{using(var s=new ServiceController(App.ServiceName)){if(s.Status!=ServiceControllerStatus.Stopped){s.Stop();s.WaitForStatus(ServiceControllerStatus.Stopped,TimeSpan.FromSeconds(35));}}}catch(InvalidOperationException){}}
    internal static void Remove(){StopOwn();Native.Remove();int old=2;string path=Path.Combine(App.Bin,"original-service-start.txt");if(File.Exists(path))Int32.TryParse(File.ReadAllText(path),out old);Native.SetStartup("ESurfingSvr",(uint)old);}
}
internal static class Native {
    [DllImport("advapi32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern IntPtr OpenSCManager(string machine,string database,uint access);
    [DllImport("advapi32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern IntPtr OpenService(IntPtr manager,string name,uint access);
    [DllImport("advapi32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern IntPtr CreateService(IntPtr manager,string name,string display,uint access,uint type,uint start,uint error,string binary,string group,IntPtr tag,string dependencies,string account,string password);
    [DllImport("advapi32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern bool ChangeServiceConfig(IntPtr service,uint type,uint start,uint error,string binary,string group,IntPtr tag,string dependencies,string account,string password,string display);
    [DllImport("advapi32.dll",SetLastError=true)]static extern bool DeleteService(IntPtr service);
    [DllImport("advapi32.dll")]static extern bool CloseServiceHandle(IntPtr handle);
    internal static void Install(string exe) {
        var manager=OpenSCManager(null,null,3);if(manager==IntPtr.Zero)throw new Win32Exception(Marshal.GetLastWin32Error());
        IntPtr service=IntPtr.Zero;
        try{string binary="\""+exe+"\" --service";service=OpenService(manager,App.ServiceName,0xF01FF);
            if(service==IntPtr.Zero)service=CreateService(manager,App.ServiceName,"CampusLink 校园网自动连接",0xF01FF,0x10,2,1,binary,null,IntPtr.Zero,"Tcpip\0\0","NT AUTHORITY\\LocalService",null);
            else if(!ChangeServiceConfig(service,0xffffffff,2,1,binary,null,IntPtr.Zero,"Tcpip\0\0","NT AUTHORITY\\LocalService",null,null))throw new Win32Exception(Marshal.GetLastWin32Error());
            if(service==IntPtr.Zero)throw new Win32Exception(Marshal.GetLastWin32Error());
        }finally{if(service!=IntPtr.Zero)CloseServiceHandle(service);CloseServiceHandle(manager);}
    }
    internal static void SetStartup(string name,uint mode){var manager=OpenSCManager(null,null,1);if(manager==IntPtr.Zero)throw new Win32Exception(Marshal.GetLastWin32Error());var service=OpenService(manager,name,2);try{if(service==IntPtr.Zero){if(Marshal.GetLastWin32Error()==1060)return;throw new Win32Exception(Marshal.GetLastWin32Error());}if(!ChangeServiceConfig(service,0xffffffff,mode,0xffffffff,null,null,IntPtr.Zero,null,null,null,null))throw new Win32Exception(Marshal.GetLastWin32Error());}finally{if(service!=IntPtr.Zero)CloseServiceHandle(service);CloseServiceHandle(manager);}}
    internal static void Remove(){var manager=OpenSCManager(null,null,1);var service=OpenService(manager,App.ServiceName,0x10000);try{if(service!=IntPtr.Zero&&!DeleteService(service))throw new Win32Exception(Marshal.GetLastWin32Error());}finally{if(service!=IntPtr.Zero)CloseServiceHandle(service);if(manager!=IntPtr.Zero)CloseServiceHandle(manager);}}
}
