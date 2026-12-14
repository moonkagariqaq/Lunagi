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
using Microsoft.Win32.SafeHandles;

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
        if(args.Length==1 && args[0]=="--remove-auto") {try {Installer.Remove();Environment.ExitCode=0;}catch {Environment.ExitCode=1;MessageBox.Show("未能确认后台已移除且机器级凭据已清理，请检查后重试。","校园连接");}return;}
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
        byte[] bytes;
        using(var s=Assembly.GetExecutingAssembly().GetManifestResourceStream("campus-core"))
        using(var m=new MemoryStream()){if(s==null)throw new IOException("认证模块缺失");s.CopyTo(m);bytes=m.ToArray();}
        Directory.CreateDirectory(directory);
        string hash;using(var sha=SHA256.Create())hash=BitConverter.ToString(sha.ComputeHash(bytes)).Replace("-","");
        string path=Path.Combine(directory,"campus-core.exe");bool good=false;
        if(File.Exists(path))using(var sha=SHA256.Create())using(var f=File.OpenRead(path))good=BitConverter.ToString(sha.ComputeHash(f)).Replace("-","")==hash;
        if(!good)File.WriteAllBytes(path,bytes);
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
}
internal static class Store {
    static string LocalFile {get{return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"CampusLink","settings.dat");}}
    internal static string MachineFile {get{return Path.Combine(App.Data,"settings.dat");}}
    internal static Settings Read(bool machineOnly=false) {
        string path=machineOnly?MachineFile:LocalFile;
        if(!File.Exists(path))return new Settings{Smart=true,Automatic=false,Remember=false};
        byte[] bytes=File.ReadAllBytes(path);
        var scope=path==MachineFile?DataProtectionScope.LocalMachine:DataProtectionScope.CurrentUser;
        var result=App.Json.Deserialize<Settings>(Encoding.UTF8.GetString(ProtectedData.Unprotect(bytes,null,scope)));
        return result??new Settings();
    }
    internal static void Save(Settings settings,bool machine=false) {
        string path=machine?MachineFile:LocalFile;
        Directory.CreateDirectory(Path.GetDirectoryName(path));
        var copy=new Settings {User=settings.Remember?settings.User:"",Password=settings.Remember?settings.Password:"",Remember=settings.Remember,Automatic=settings.Automatic&&settings.Remember,Network=settings.Network,Smart=settings.Smart,AutoPortalIP=settings.AutoPortalIP,Portal=settings.Portal,OwnerSid=settings.OwnerSid};
        byte[] encrypted=ProtectedData.Protect(Encoding.UTF8.GetBytes(App.Json.Serialize(copy)),null,path==MachineFile?DataProtectionScope.LocalMachine:DataProtectionScope.CurrentUser);
        string temp=path+"."+Guid.NewGuid().ToString("N")+".tmp";
        File.WriteAllBytes(temp,encrypted);
        if(File.Exists(path))File.Replace(temp,path,null);else File.Move(temp,path);
    }
    const uint ReadAttributes=0x80, DeleteAccess=0x10000, OpenExisting=3;
    const uint ShareRead=1, OpenReparsePoint=0x00200000, BackupSemantics=0x02000000;
    const uint DirectoryBit=0x10, ReparseBit=0x400;
    [StructLayout(LayoutKind.Sequential)] struct AttributeTag {internal uint Attributes,Tag;}
    [DllImport("kernel32.dll",EntryPoint="CreateFileW",CharSet=CharSet.Unicode,SetLastError=true,ExactSpelling=true)]
    static extern SafeFileHandle OpenFile(string path,uint access,uint share,IntPtr security,uint mode,uint flags,IntPtr template);
    [DllImport("kernel32.dll",SetLastError=true)] static extern bool GetFileInformationByHandleEx(SafeFileHandle file,int kind,out AttributeTag value,uint size);
    [DllImport("kernel32.dll",SetLastError=true)] static extern bool SetFileInformationByHandle(SafeFileHandle file,int kind,ref byte value,uint size);
    static SafeFileHandle OpenOrdinary(string path,bool directory) {
        // Deny write/delete sharing on ancestor handles until the target is closed.
        var file=OpenFile(path,ReadAttributes|(directory?0u:DeleteAccess),directory?ShareRead:0u,IntPtr.Zero,OpenExisting,OpenReparsePoint|BackupSemantics,IntPtr.Zero);
        if(file.IsInvalid){int error=Marshal.GetLastWin32Error();file.Dispose();if(error==2||error==3)return null;throw new Win32Exception(error);}
        try {
            AttributeTag value;
            if(!GetFileInformationByHandleEx(file,9,out value,8))throw new Win32Exception(Marshal.GetLastWin32Error());
            if(!IsOrdinaryCredentialEntry(value.Attributes,directory))throw new IOException("后台凭据路径不是普通文件或目录");
            return file;
        }catch{file.Dispose();throw;}
    }
    internal static bool IsOrdinaryCredentialEntry(uint attributes,bool directory) {
        return (attributes&ReparseBit)==0&&((attributes&DirectoryBit)!=0)==directory;
    }
    internal static void RemoveMachineCredentials() { RemoveExactCredentials(MachineFile); }
    internal static void RemoveExactCredentials(string location) {
        string path=Path.GetFullPath(location), volume=Path.GetPathRoot(path);
        if(volume==null||volume.Length!=3||volume[1]!=':')throw new IOException("后台凭据不是本机磁盘路径");
        string[] directories=Path.GetDirectoryName(path).Substring(volume.Length).Split(Path.DirectorySeparatorChar);
        var parents=new List<SafeFileHandle>();
        try {
            string current=volume;
            var root=OpenOrdinary(current,true);if(root==null)throw new IOException("后台凭据磁盘不存在");parents.Add(root);
            // Hold each ordinary ancestor while removing only the exact machine settings file.
            foreach(var component in directories) {
                current=Path.Combine(current,component);
                var dir=OpenOrdinary(current,true);if(dir==null)return;
                parents.Add(dir);
            }
            using(var file=OpenOrdinary(path,false)) {
                if(file==null)return;
                byte markDelete=1; // FILE_DISPOSITION_INFO.DeleteFile is a Windows BOOLEAN.
                if(!SetFileInformationByHandle(file,4,ref markDelete,1))throw new Win32Exception(Marshal.GetLastWin32Error());
            }
            using(var remaining=OpenOrdinary(path,false)) {
                if(remaining!=null)throw new IOException("后台凭据仍存在");
            }
        }finally{for(int i=parents.Count-1;i>=0;i--)parents[i].Dispose();}
    }
}
internal sealed class Adapter {
    public string Name,IP,DNS,Gateway;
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
    public string[] Logs=new string[0];
}
internal sealed class AuthEngine : IDisposable {
    readonly Journal history; volatile bool check; int failures; string bound="";
    readonly object gate=new object();readonly List<string> logs=new List<string>();
    readonly bool machine;readonly string corePath;
    volatile bool quit,desired,restart;Process process;StreamWriter input;Thread worker;Settings sessionSettings,activeSettings;readonly IntPtr job;
    string state="idle",message="尚未连接",network="";
    internal AuthEngine(bool serviceMode,string testDirectory=null) {
        machine=serviceMode;history=new Journal(machine,testDirectory);
        job=ChildJob.Create();
        corePath=serviceMode?Path.Combine(App.Bin,"campus-core.exe"):App.ExtractCore(Path.Combine(Path.GetTempPath(),"CampusLink-v2",Assembly.GetExecutingAssembly().ManifestModule.ModuleVersionId.ToString()));
    }
    internal void Start() {desired=machine&&Store.Read(true).Automatic;worker=new Thread(Loop){IsBackground=true};worker.Start();}
    internal void Connect(Settings settings=null){lock(gate){bool wasDesired=desired;bool changed=settings!=null&&(activeSettings==null||settings.User!=activeSettings.User||settings.Password!=activeSettings.Password||settings.Network!=activeSettings.Network||settings.Portal!=activeSettings.Portal||settings.AutoPortalIP!=activeSettings.AutoPortalIP||settings.Smart!=activeSettings.Smart);if(settings!=null)sessionSettings=new JavaScriptSerializer().Deserialize<Settings>(new JavaScriptSerializer().Serialize(settings));desired=true;failures=0;check=true;if(process!=null&&(!wasDesired||changed))restart=true;}}
    internal void Check(){lock(gate){if(desired)check=true;}}
    internal void Disconnect(){lock(gate){desired=false;check=false;sessionSettings=null;SignalStop();Set("idle","已断开");}}
    internal Snapshot Read(){lock(gate)return new Snapshot {Version="2.1.1",Since=history.Since,Heartbeat=history.Beat,Drops=history.Today(false),Recoveries=history.Today(true),Running=process!=null,Desired=desired,Installed=machine,State=state,Message=message,Network=network,Logs=logs.ToArray()};}
    void Set(string kind,string text){lock(gate){if(!desired&&kind!="idle"&&kind!="rejected")return;history.Event(kind);state=kind;message=text;if(logs.Count==0||!logs[logs.Count-1].EndsWith(text)){logs.Add(DateTime.Now.ToString("HH:mm:ss")+"  "+text);if(logs.Count>120)logs.RemoveAt(0);}}}
    void SignalStop(){lock(gate){try{if(input!=null)input.WriteLine("{\"action\":\"stop\"}");}catch{}}}
    void Loop() {
        while(!quit) {
            if(!desired){Thread.Sleep(500);continue;}check=false;
            Settings s;Adapter adapter;
            try{lock(gate)s=sessionSettings;s=s??Store.Read(machine);adapter=Adapter.Pick(s);}catch{Set("error","读取本机配置失败");Pause(10);continue;}
            if(s.User.Length==0||s.Password.Length==0){desired=false;Set("idle","请先保存账号和密码");continue;}
            if(adapter==null){Set("waiting","等待校园网网卡就绪…");Pause(2);continue;}
            restart=false;check=false;bound=adapter.Name+"|"+adapter.IP;bool loginRejected=false;
            Process p=null;
            try {
                Set("connecting","正在连接校园网…");lock(gate)network=adapter.Name;
                bool autoRoute=Router.Enabled(s);
                string wan=autoRoute?Router.Read(adapter):"";
                var monitor=new WanMonitor();var refresh=Stopwatch.StartNew();
                if(autoRoute)Set("connecting",wan!=""?"已识别路由器，正在连接…":"正在确认连接方式…");
                p=new Process {StartInfo=new ProcessStartInfo(corePath) {UseShellExecute=false,CreateNoWindow=true,RedirectStandardInput=true,RedirectStandardOutput=true,RedirectStandardError=true,StandardOutputEncoding=Encoding.UTF8,StandardErrorEncoding=Encoding.UTF8}};
                p.OutputDataReceived+=delegate(object sender,DataReceivedEventArgs e){if(e.Data==null)return;try{lock(gate){if(!desired||quit||restart)return;
                    var item=new JavaScriptSerializer().Deserialize<Dictionary<string,string>>(e.Data);string type=item["type"],text=item["message"];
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
                    else if(type=="status"&&Read().State!="online")Set("connecting",text);
                }}catch{}};
                p.ErrorDataReceived+=delegate(object sender,DataReceivedEventArgs e){lock(gate){if(e.Data!=null&&desired&&!quit&&!restart)Set("error","认证模块异常，稍后重试");}};
                lock(gate){
                    if(!desired||quit)continue;
                    p.Start();ChildJob.Assign(job,p.Handle);
                    process=p;activeSettings=s;input=new StreamWriter(p.StandardInput.BaseStream,new UTF8Encoding(false),1024,true){AutoFlush=true};
                    input.WriteLine(new JavaScriptSerializer().Serialize(new Dictionary<string,object>{{"action","start"},{"user",s.User},{"password",s.Password},{"interface",adapter.Name},{"dns",adapter.DNS},{"portal",Router.Entry(s,wan)},{"autoPortalIP",s.AutoPortalIP||s.Smart},{"direct",!s.AutoPortalIP}}));}
                p.BeginOutputReadLine();p.BeginErrorReadLine();
                int polls=0;
                while(!p.WaitForExit(500)){
                    if(desired&&!quit&&!restart&&(check||++polls>=10)){
                        bool force=check;check=false;polls=0;
                        var current=Adapter.Pick(s);
                        if(current==null||current.Name+"|"+current.IP!=bound) restart=true;
                        else if(force)lock(gate){if(desired)input.WriteLine("{\"action\":\"check\"}");}
                    }
                    if(autoRoute&&!quit&&desired&&!restart&&refresh.Elapsed.TotalSeconds>=60){
                        string fresh=Router.Read(adapter);
                        if(fresh!=""&&fresh!=wan){
                            monitor.Changed(wan,fresh);Thread.Sleep(1000);
                            if(desired&&!quit&&monitor.Changed(wan,Router.Read(adapter)))restart=true;
                        }
                        refresh.Restart();
                    }
                    if(quit||!desired||restart){SignalStop();if(!p.WaitForExit(25000))p.Kill();break;}}
                p.WaitForExit();
            }catch{lock(gate)if(desired&&!quit)Set("error","连接暂不可用，正在等待网络恢复");}
            finally {lock(gate){try{if(p!=null&&!p.HasExited)p.Kill();}catch{}process=null;input=null;activeSettings=null;}if(p!=null)p.Dispose();}
            int delay=0;
            lock(gate){
                if(loginRejected&&desired&&!restart){desired=false;Set("rejected","登录被拒绝，请检查账号、出口地址和旧会话");}
                if(desired&&!quit){
                    delay=restart?1:RetryDelay(failures); failures=Math.Min(4,failures+1);
                    Set("waiting",(state=="error"?message:"连接中断")+" · "+delay+" 秒后重试");
                }
            }
            if(delay>0){
                for(int i=0;i<delay&&!quit&&desired&&!check;i++){
                    Pause(1);
                    if(i%3==2)try{var fresh=Adapter.Pick(s);if(fresh==null||fresh.Name+"|"+fresh.IP!=bound)break;}catch{}
                }
            }
        }
    }
    internal static int RetryDelay(int index){return new[]{5,15,30,60,300}[Math.Min(4,index)];}
    void Pause(int seconds){for(int i=0;i<seconds*10&&!quit&&desired&&!check;i++)Thread.Sleep(100);}
    public void Dispose(){lock(gate){quit=true;desired=false;sessionSettings=null;SignalStop();}if(worker!=null&&!worker.Join(30000)){lock(gate){try{if(process!=null)process.Kill();}catch{}}}ChildJob.Close(job);}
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
    [DllImport("kernel32.dll",SetLastError=true)] static extern bool GetNamedPipeServerProcessId(SafePipeHandle pipe,out uint pid);
    internal static void WriteVerified(Func<uint> servicePid,Func<uint> peerPid,Action write) {
        uint before=servicePid(),peer=peerPid(),after=servicePid();
        if(before==0||before!=peer||peer!=after)throw new IOException("无法确认校园连接后台身份");
        write();
    }
    internal static Snapshot Send(string action,Settings settings=null) {
        using(var pipe=new NamedPipeClientStream(".",App.PipeName,PipeDirection.InOut,PipeOptions.None,TokenImpersonationLevel.Identification)) {
            pipe.Connect(1200);
            using(var writer=new StreamWriter(pipe,new UTF8Encoding(false),4096,true))
            using(var reader=new StreamReader(pipe,new UTF8Encoding(false),false,4096,true)) {
                WriteVerified(Native.RunningServicePid,()=>{uint pid;return GetNamedPipeServerProcessId(pipe.SafePipeHandle,out pid)?pid:0;},()=>{
                    writer.WriteLine(settings==null?action:new JavaScriptSerializer().Serialize(new ConnectRequest{Action=action,Settings=settings}));
                    writer.Flush();
                });
                var read=reader.ReadLineAsync();
                if(!read.Wait(2000))throw new System.TimeoutException();
                return new JavaScriptSerializer().Deserialize<Snapshot>(read.Result);
            }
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
    internal static void Remove(){Native.Remove(Store.RemoveMachineCredentials);int old=2;string path=Path.Combine(App.Bin,"original-service-start.txt");if(File.Exists(path))Int32.TryParse(File.ReadAllText(path),out old);Native.SetStartup("ESurfingSvr",(uint)old);}
}
internal static class Native {
    [DllImport("advapi32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern IntPtr OpenSCManager(string machine,string database,uint access);
    [DllImport("advapi32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern IntPtr OpenService(IntPtr manager,string name,uint access);
    [DllImport("advapi32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern IntPtr CreateService(IntPtr manager,string name,string display,uint access,uint type,uint start,uint error,string binary,string group,IntPtr tag,string dependencies,string account,string password);
    [DllImport("advapi32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern bool ChangeServiceConfig(IntPtr service,uint type,uint start,uint error,string binary,string group,IntPtr tag,string dependencies,string account,string password,string display);
    [DllImport("advapi32.dll",SetLastError=true)]static extern bool DeleteService(IntPtr service);
    [DllImport("advapi32.dll")]static extern bool CloseServiceHandle(IntPtr handle);
    [StructLayout(LayoutKind.Sequential)] struct ServiceStatus {
        internal uint Type,State,Accepted,Win32Exit,ServiceExit,Checkpoint,WaitHint;
    }
    [StructLayout(LayoutKind.Sequential)] struct ProcessStatus {
        internal ServiceStatus Status;
        internal uint Pid,Flags;
    }
    [DllImport("advapi32.dll",SetLastError=true)] static extern bool QueryServiceStatusEx(IntPtr service,int level,out ProcessStatus status,uint size,out uint needed);
    [DllImport("advapi32.dll",SetLastError=true)] static extern bool ControlService(IntPtr service,uint control,out ServiceStatus status);
    static ProcessStatus Status(IntPtr service) {
        ProcessStatus value;uint needed;
        if(!QueryServiceStatusEx(service,0,out value,(uint)Marshal.SizeOf(typeof(ProcessStatus)),out needed))throw new Win32Exception(Marshal.GetLastWin32Error());
        return value;
    }
    internal static uint RunningServicePid() {
        var manager=OpenSCManager(null,null,1);if(manager==IntPtr.Zero)throw new Win32Exception(Marshal.GetLastWin32Error());
        IntPtr service=IntPtr.Zero;
        try {
            service=OpenService(manager,App.ServiceName,4);
            if(service==IntPtr.Zero)throw new Win32Exception(Marshal.GetLastWin32Error());
            var value=Status(service);
            return value.Status.State==4&&(value.Status.Type&0x30)==0x10?value.Pid:0;
        }finally{if(service!=IntPtr.Zero)CloseServiceHandle(service);CloseServiceHandle(manager);}
    }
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
    internal static void Remove(Action stopped) {
        var manager=OpenSCManager(null,null,1);if(manager==IntPtr.Zero)throw new Win32Exception(Marshal.GetLastWin32Error());
        IntPtr service=IntPtr.Zero;
        try {
            service=OpenService(manager,App.ServiceName,0x10000|2|4|0x20);
            if(service==IntPtr.Zero){int error=Marshal.GetLastWin32Error();if(error!=1060)throw new Win32Exception(error);stopped();return;}
            // Prevent automatic or recovery restart before deleting service configuration.
            if(!ChangeServiceConfig(service,0xffffffff,4,0xffffffff,null,null,IntPtr.Zero,null,null,null,null))throw new Win32Exception(Marshal.GetLastWin32Error());
            var elapsed=Stopwatch.StartNew();
            while(true) {
                uint state=Status(service).Status.State;
                if(state==1)break;
                if(elapsed.Elapsed>=TimeSpan.FromSeconds(35))throw new System.TimeoutException("后台服务未能停止");
                if(state==4||state==7) {
                    ServiceStatus ignored;
                    if(!ControlService(service,1,out ignored)) {
                        int error=Marshal.GetLastWin32Error();
                        if(error!=1061&&error!=1062)throw new Win32Exception(error);
                    }
                }
                Thread.Sleep(200);
            }
            stopped();
            if(!DeleteService(service))throw new Win32Exception(Marshal.GetLastWin32Error());
        }finally{if(service!=IntPtr.Zero)CloseServiceHandle(service);CloseServiceHandle(manager);}
    }
}
