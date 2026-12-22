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

[assembly: AssemblyProduct("Lunagi")] [assembly: AssemblyTitle("Lunagi · 月澜")]
[assembly: AssemblyVersion("4.0.0.3")]
[assembly: AssemblyFileVersion("4.0.0.5")]
// WPF owns presentation only. The installed service is the single embedded Go binary.
internal static class App {
    internal const string Release="minimal-3";
    internal const string ServiceName="LunagiSingle", PipeName="Lunagi.Single.Control";
    internal static readonly string Root=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData),"Lunagi-Single");
    internal static readonly string Bin=Path.Combine(Root,"bin"), Data=Path.Combine(Root,"data");
    internal static readonly JavaScriptSerializer Json=new JavaScriptSerializer();
    [STAThread] static void Main(string[] args) {
        if(args.Length==1 && args[0]=="--self-test") {try{SelfTest();}catch{Environment.ExitCode=1;}return;}
        if(args.Length!=0&&(args[0]=="--install-auto"||args[0]=="--remove-auto"||args[0]=="--rollback"||args[0]=="--update"||args[0]=="--update-newer")){
            try{
                Installer.RequireAdministrator();
                bool acquired;
                using(var exclusive=new Mutex(true,@"Global\Lunagi.Single.Administration",out acquired)){
                    if(!acquired)throw new InvalidOperationException("已有后台管理操作正在进行");
                    if(args[0]=="--install-auto"&&args.Length==2)Installer.Install(args[1]);
                    else if(args[0]=="--remove-auto"&&args.Length==1)Installer.Remove();
                    else if((args[0]=="--rollback"||args[0]=="--update"||args[0]=="--update-newer")&&args.Length==1)Environment.ExitCode=Updater.Run(args[0]=="--rollback",args[0]=="--update-newer");
                    else Environment.ExitCode=1;
                }
            }catch(Exception e){Environment.ExitCode=1;MessageBox.Show("后台操作未完成："+e.Message,"Lunagi");}
            return;
        }
#if PREVIEW
        if(args.Length==2&&args[0]=="--preview"){MainWindow.Preview(args[1]);return;}
#endif
        if(args.Length!=0)return;
        bool created;
        using(var mutex=new Mutex(true,"Local\\Lunagi.WYU.RC.UI."+WindowsIdentity.GetCurrent().User.Value,out created)) {
            bool upgrading=false;
            if(!created){
                if(!GuiWake.TakeOver(mutex,out upgrading))return;
            }
            try{
            Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
            var app=new System.Windows.Application{ShutdownMode=System.Windows.ShutdownMode.OnExplicitShutdown};
            if(args.Length==0&&!MainWindow.Welcome()){app.Shutdown();return;}
            if(!Installed){
                if(MessageBox.Show("连接需要安装 Windows 后台服务。安装需要管理员权限，退出界面后服务仍会运行。将导入本账号原有的便携配置，开机自动连接默认关闭。是否继续？","Lunagi",MessageBoxButtons.YesNo)!=DialogResult.Yes){app.Shutdown();return;}
                try{
                    using(var p=Process.Start(new ProcessStartInfo(Assembly.GetExecutingAssembly().Location,"--install-auto "+WindowsIdentity.GetCurrent().User.Value){UseShellExecute=true,Verb="runas"})){
                        p.WaitForExit();
                        if(p.ExitCode!=0||!Installed){app.Shutdown();return;}
                    }
                }catch(Win32Exception){app.Shutdown();return;}
            }
            MainWindow window;try{window=new MainWindow(null);}catch{MessageBox.Show("配置文件不可用，请确认安装账号及文件权限。","Lunagi");app.Shutdown();return;}
            GuiWake.Listen(window);
            app.MainWindow=window;
            app.ShutdownMode=System.Windows.ShutdownMode.OnMainWindowClose;
            window.Loaded+=delegate{window.OfferCoreUpdate(upgrading);};
            app.Run(window);
            }finally{mutex.ReleaseMutex();}
        }
    }
    internal static bool Installed {get {try {using(var svc=new ServiceController(ServiceName)){return svc.Status!=0;}}catch{return false;}}}
    internal static string ExtractCore(string directory) {
        Directory.CreateDirectory(directory);
        string path=Path.Combine(directory,"lunagi-service.exe");
        using(var source=Assembly.GetExecutingAssembly().GetManifestResourceStream("campus-core")){
            if(source==null)throw new IOException("认证模块缺失");
            if(File.Exists(path)){
                using(var file=File.OpenRead(path))
                using(var sha=SHA256.Create())
                    if(file.Length==source.Length&&sha.ComputeHash(file).SequenceEqual(sha.ComputeHash(source)))return path;
                source.Position=0;
            }
            string stage=path+"."+Guid.NewGuid().ToString("N")+".tmp";
            try{
                using(var output=new FileStream(stage,FileMode.CreateNew,FileAccess.Write,FileShare.None))source.CopyTo(output);
                if(File.Exists(path))File.Replace(stage,path,null);else File.Move(stage,path);
            }finally{File.Delete(stage);}
        }
        return path;
    }
    internal static bool ValidPortal(Uri url){
        var query=System.Web.HttpUtility.ParseQueryString(url.Query);
        foreach(string k in query.AllKeys){
            System.Net.IPAddress ip;
            if((k!="wlanuserip"&&k!="wlanacip")||query.GetValues(k).Length!=1||!System.Net.IPAddress.TryParse(query[k],out ip)||ip.AddressFamily!=AddressFamily.InterNetwork||ip.ToString()!=query[k])return false;
        }
        return url.Scheme=="http"&&url.HostNameType==UriHostNameType.IPv4&&url.Port==7001&&url.UserInfo==""&&url.Fragment==""&&url.AbsolutePath=="/index.cgi"&&url.AbsoluteUri.Length<=2048;
    }
    internal static void EnsureOldStopped(bool automatic){
        using(var key=Registry.LocalMachine.OpenSubKey(@"SYSTEM\CurrentControlSet\Services\LunagiWyuRC")){
            if(key==null)return;
            using(var service=new ServiceController("LunagiWyuRC")){
                if(service.Status!=ServiceControllerStatus.Stopped||automatic&&Convert.ToInt32(key.GetValue("Start",2))==2)
                    throw new InvalidOperationException("请先停止旧版服务，安装前还需关闭其自动启动。旧版不会被覆盖。");
            }
        }
    }
    static void SelfTest() {
        var s=new Settings {User="unit-test-user",Password="not-a-real-password",Remember=true};
        byte[] encrypted=ProtectedData.Protect(Encoding.UTF8.GetBytes(Json.Serialize(s)),null,DataProtectionScope.CurrentUser);
        if(Encoding.UTF8.GetString(encrypted).Contains(s.Password))throw new Exception("Plaintext credential leak");
        var restored=Json.Deserialize<Settings>(Encoding.UTF8.GetString(ProtectedData.Unprotect(encrypted,null,DataProtectionScope.CurrentUser)));
        if(restored.Password!=s.Password)throw new Exception("Credential round trip failed");
        if(Adapter.List().Count==0)throw new Exception("No physical adapter available");
        Console.WriteLine("DPAPI round trip and automatic physical adapter selection: PASS");
    }
}

// One no-argument "show" signal. No commands or data cross this boundary.
internal static class GuiWake {
    static readonly string mark="Lunagi.GUI.Show.v1."+WindowsIdentity.GetCurrent().User.Value;
    static readonly uint show=RegisterWindowMessage(mark);
    static readonly IntPtr accepted=new IntPtr(1);
    delegate bool EnumProc(IntPtr hwnd,IntPtr ignored);
    [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern uint RegisterWindowMessage(string text);
    [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern bool SetProp(IntPtr h,string key,IntPtr value);
    [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern IntPtr RemoveProp(IntPtr h,string key);
    [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern IntPtr GetProp(IntPtr h,string key);
    [DllImport("user32.dll")] static extern bool EnumWindows(EnumProc call,IntPtr data);
    [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern IntPtr SendMessageTimeout(IntPtr h,uint msg,IntPtr w,IntPtr l,uint flags,uint timeout,out UIntPtr result);
    [DllImport("user32.dll")] static extern bool SetForegroundWindow(IntPtr h);
    [DllImport("user32.dll")] static extern IntPtr GetLastActivePopup(IntPtr h);
    [DllImport("user32.dll")] static extern bool IsWindowEnabled(IntPtr h);
    [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr h);

    internal static void Listen(MainWindow window){
        if(show==0)return;
        Process approved=null;bool offering=false;
        window.SourceInitialized+=delegate{
            var src=(System.Windows.Interop.HwndSource)System.Windows.PresentationSource.FromVisual(window);
            if(src==null)return;
            IntPtr h=src.Handle;
            src.AddHook(delegate(IntPtr hwnd,int msg,IntPtr w,IntPtr l,ref bool handled){
                if((uint)msg==handoff&&handoff!=0&&w.ToInt64()>0&&w.ToInt64()<=Int32.MaxValue){
                    handled=true;
                    if(!IsWindowEnabled(hwnd)||!window.CanHandoff||offering)return IntPtr.Zero;
                    int pid=w.ToInt32();
                    if(l==new IntPtr(1)){
                        if(approved==null||approved.Id!=pid||approved.HasExited)return IntPtr.Zero;
                        approved.Dispose();approved=null;
                        window.Dispatcher.BeginInvoke(new Action(window.ExitInterface));
                        return accepted;
                    }
                    if(l!=IntPtr.Zero)return IntPtr.Zero;
                    if(approved!=null){approved.Dispose();approved=null;}
                    using(var peer=LocalPeer.Open(pid)){
                        if(peer==null||peer.Version.CompareTo(LocalPeer.ThisVersion)<=0)return IntPtr.Zero;
                        offering=true;
                        try{
                            window.Open();
                            if(!System.Windows.MessageBox.Show(window,
                                "切换到新版 Lunagi "+peer.Version+"？\n"+peer.Path+"\n\n请确认这是你下载的版本。仅更换界面时不会断网；如需更新后台，可能短暂断网，并由 Windows 请求授权。",
                                "更新 Lunagi",System.Windows.MessageBoxButton.YesNo,System.Windows.MessageBoxImage.Question,System.Windows.MessageBoxResult.No).Equals(System.Windows.MessageBoxResult.Yes)||peer.Handle.HasExited)return IntPtr.Zero;
                            approved=peer.Detach();return accepted;
                        }finally{offering=false;}
                    }
                }
                if((uint)msg!=show||w!=IntPtr.Zero||l!=IntPtr.Zero)return IntPtr.Zero;
                handled=true;
                // Don't dismiss or switch away from an active settings/file dialog.
                if(IsWindowEnabled(hwnd))window.Open();
                return accepted;
            });
            SetProp(h,mark,accepted);
            if(handoff!=0)SetProp(h,mark+".Upgrade",accepted);
            window.Closed+=delegate{RemoveProp(h,mark);RemoveProp(h,mark+".Upgrade");if(approved!=null)approved.Dispose();};
        };
    }
    static readonly uint handoff=RegisterWindowMessage(mark+".Upgrade");
    [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr hwnd,out int pid);
    static IntPtr FindOwner(){
        IntPtr owner=IntPtr.Zero;
        EnumWindows(delegate(IntPtr h,IntPtr ignored){
            if(GetProp(h,mark)!=accepted)return true;
            owner=h;return false;
        },IntPtr.Zero);
        return owner;
    }
    static bool Ask(IntPtr h,IntPtr pid,int phase,uint ms){
        UIntPtr reply;
        return SendMessageTimeout(h,handoff,pid,new IntPtr(phase),0x0002|0x0020,ms,out reply)!=IntPtr.Zero&&reply==new UIntPtr(1);
    }
    internal static bool TakeOver(Mutex mutex,out bool upgrading){
        upgrading=false;
        IntPtr owner=FindOwner();
        if(owner==IntPtr.Zero||show==0){MessageBox.Show("请先从托盘退出原界面，再打开新版。后台连接不会停止。","Lunagi");return false;}
        int pid;GetWindowThreadProcessId(owner,out pid);
        using(var active=LocalPeer.Open(pid)){
            if(active!=null&&LocalPeer.ThisVersion.CompareTo(active.Version)>0){
                if(handoff==0||GetProp(owner,mark+".Upgrade")!=accepted){
                    TryShow(owner);MessageBox.Show("请从托盘退出旧界面一次，再打开新版。后台连接不会停止。","Lunagi");return false;
                }
                using(var self=Process.GetCurrentProcess()){
                    IntPtr me=new IntPtr(self.Id);
                    if(!Ask(owner,me,0,120000)||!Ask(owner,me,1,1500))return false;
                }
                try{if(!mutex.WaitOne(5000)){MessageBox.Show("旧界面尚未退出，后台仍在运行。请稍后再打开。","Lunagi");return false;}}
                catch(AbandonedMutexException){}
                upgrading=true;return true;
            }
        }
        if(!TryShow(owner))MessageBox.Show("原界面暂未响应，请稍后再试。","Lunagi");
        return false;
    }
    static bool TryShow(IntPtr owner){
        UIntPtr reply;
        if(SendMessageTimeout(owner,show,IntPtr.Zero,IntPtr.Zero,0x0002|0x0020,1200,out reply)==IntPtr.Zero||reply!=new UIntPtr(1))return false;
        // The new process came from the user's click. Ask Windows for focus;
        // never override the foreground lock or mark any window topmost.
        IntPtr popup=GetLastActivePopup(owner);
        SetForegroundWindow(popup!=IntPtr.Zero&&IsWindowVisible(popup)?popup:owner);
        return true;
    }
}

// Read identity from the actual running process, never execute a path sent by a peer.
// Neither product metadata nor account identity is a publisher signature; the user
// sees the full local path and explicitly confirms the unsigned package.
internal sealed class LocalPeer:IDisposable{
    internal Process Handle;internal string Path;internal Version Version;
    internal static Version ThisVersion {get{return VersionOf(Assembly.GetExecutingAssembly().Location);}}
    static Version VersionOf(string file){var v=FileVersionInfo.GetVersionInfo(file);return new Version(v.FileMajorPart,v.FileMinorPart,v.FileBuildPart,v.FilePrivatePart);}
    [DllImport("advapi32.dll",SetLastError=true)] static extern bool OpenProcessToken(IntPtr process,int access,out IntPtr token);
    [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr h);
    internal static LocalPeer Open(int pid){
        Process p=null;try{
            p=Process.GetProcessById(pid);
            using(var me=Process.GetCurrentProcess())if(p.SessionId!=me.SessionId)return null;
            IntPtr token;if(!OpenProcessToken(p.Handle,8,out token))return null;
            try{using(var who=new WindowsIdentity(token))using(var me=WindowsIdentity.GetCurrent())if(!who.User.Equals(me.User))return null;}finally{CloseHandle(token);}
            string f=p.MainModule.FileName;
            if(!System.IO.Path.IsPathRooted(f)||new Uri(f).IsUnc||new DriveInfo(System.IO.Path.GetPathRoot(f)).DriveType==DriveType.Network||
               !String.Equals(System.IO.Path.GetFileName(f),"Lunagi.exe",StringComparison.OrdinalIgnoreCase)||FileVersionInfo.GetVersionInfo(f).ProductName!="Lunagi")return null;
            var peer=new LocalPeer{Handle=p,Path=f,Version=VersionOf(f)};p=null;return peer;
        }catch(Win32Exception){return null;}catch(InvalidOperationException){return null;}catch(ArgumentException){return null;}catch(IOException){return null;}catch(UnauthorizedAccessException){return null;}finally{if(p!=null)p.Dispose();}
    }
    internal Process Detach(){Process p=Handle;Handle=null;return p;}
    public void Dispose(){if(Handle!=null)Handle.Dispose();}
}

internal sealed class Settings {
    public string AccountVersion="",User="",Password="",Network="",Portal="http://121.8.177.212:7001/index.cgi",OwnerSid="";
    // The public fields are the old on-disk / pipe names, not separate UI options.
    public bool Smart=false,AutoPortalIP=false;
    internal bool Router {get{return AutoPortalIP&&!Smart;}set{AutoPortalIP=value;Smart=!value;}}
    public bool Remember=true,Automatic=true,ManualStop=false,Rejected=false; public long PendingUntil=0;
}
internal static class Store {
    internal static string LocalRoot {get{return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Lunagi-Single");}}
    internal static string LocalFile {get{return Path.Combine(LocalRoot,"settings.dat");}}
    internal static string MachineFile {get{return Path.Combine(App.Data,"settings.dat");}}
    internal static Settings Read(){return Read(true);}
    internal static Settings Read(bool machine) {
        string path=machine?MachineFile:LocalFile;
        byte[] bytes;
        try{
            using(var f=new FileStream(path,FileMode.Open,FileAccess.Read,FileShare.ReadWrite|FileShare.Delete)){
                if(f.Length==0||f.Length>131072)throw new InvalidDataException();
                using(var r=new BinaryReader(f))bytes=r.ReadBytes((int)f.Length);
            }
        }catch(FileNotFoundException){if(machine)throw;return new Settings{Smart=true,Automatic=false,Remember=false};}
         catch(DirectoryNotFoundException){if(machine)throw;return new Settings{Smart=true,Automatic=false,Remember=false};}
        return Decode(machine,bytes);
    }
    static Settings Decode(bool machine,byte[] bytes){
        var scope=machine?DataProtectionScope.LocalMachine:DataProtectionScope.CurrentUser;
        var clear=ProtectedData.Unprotect(bytes,null,scope);
        try{
            var s=new JavaScriptSerializer().Deserialize<Settings>(Encoding.UTF8.GetString(clear));
            if(s==null||s.OwnerSid!=WindowsIdentity.GetCurrent().User.Value)throw new UnauthorizedAccessException();
            return s;
        }finally{Array.Clear(clear,0,clear.Length);}
    }
    // Validate and retire the same encrypted local file by handle. Never
    // delete an elevated target by a path controlled by the calling desktop.
    [DllImport("kernel32.dll",CharSet=CharSet.Unicode,SetLastError=true)]
    static extern uint GetFinalPathNameByHandle(Microsoft.Win32.SafeHandles.SafeFileHandle file,StringBuilder path,uint length,uint flags);
    [DllImport("kernel32.dll",SetLastError=true)]
    static extern bool SetFileInformationByHandle(Microsoft.Win32.SafeHandles.SafeFileHandle file,int kind,ref int value,uint size);
    internal static void RetirePortable(string revision){
        if(!File.Exists(LocalFile)){
            if(revision!=null)throw new IOException("未找到本地配置");
            return;
        }
        using(var f=new FileStream(LocalFile,FileMode.Open,FileSystemRights.Read|FileSystemRights.Delete,FileShare.None,4096,FileOptions.None)){
            var path=new StringBuilder(32768);
            uint n=GetFinalPathNameByHandle(f.SafeFileHandle,path,(uint)path.Capacity,0);
            if(n==0||n>=path.Capacity||!String.Equals(path.ToString(),@"\\?\"+Path.GetFullPath(LocalFile),StringComparison.OrdinalIgnoreCase))
                throw new IOException("请核实本地配置的实际路径");
            if(f.Length==0||f.Length>131072)throw new InvalidDataException();
            using(var r=new BinaryReader(f,Encoding.UTF8,true)){
                var s=Decode(false,r.ReadBytes((int)f.Length));
                if(revision!=null&&s.AccountVersion!=revision)throw new IOException("本地配置在安装时发生变化");
            }
            int remove=1;
            if(!SetFileInformationByHandle(f.SafeFileHandle,4,ref remove,4))throw new Win32Exception(Marshal.GetLastWin32Error());
        }
    }
    internal static void Save(Settings s) {
        var reply=ControlClient.Send("save",s);
        if(String.IsNullOrEmpty(reply.AccountVersion))throw new InvalidDataException();
        s.AccountVersion=reply.AccountVersion;
        if(!s.Remember)s.Automatic=false;
    }
    // Called only for the initial, protected service directory, before the first start.
    internal static void Bootstrap(Settings s){
        var plain=Encoding.UTF8.GetBytes(App.Json.Serialize(s));
        try{
            var bytes=ProtectedData.Protect(plain,null,DataProtectionScope.LocalMachine);
            using(var f=new FileStream(MachineFile,FileMode.CreateNew,FileAccess.Write,FileShare.None)){
                f.Write(bytes,0,bytes.Length);f.Flush(true);
            }
        }finally{Array.Clear(plain,0,plain.Length);}
    }
}
internal sealed class Adapter {
    public string Name,IP,DNS,Gateway;public bool Wired;
    public override string ToString(){return Name+" · "+IP;}
    internal static List<Adapter> List(NetworkInterface[] interfaces=null) {
        var result=new List<Adapter>();
        foreach(var n in interfaces??NetworkInterface.GetAllNetworkInterfaces()) {
            if(n.OperationalStatus!=OperationalStatus.Up||n.NetworkInterfaceType==NetworkInterfaceType.Loopback||n.NetworkInterfaceType==NetworkInterfaceType.Tunnel)continue;
            string description=(n.Name+" "+n.Description).ToLowerInvariant();
            if(new[]{"wintun","mihomo","clash","wi-fi direct","virtual","虚拟","meta","tap-windows"}.Any(description.Contains))continue;
            var p=n.GetIPProperties();var ip=SelectIPv4(p.UnicastAddresses.Select(a=>a.Address));if(ip==null)continue;
            var dns=p.DnsAddresses.FirstOrDefault(a=>a.AddressFamily==AddressFamily.InterNetwork);
            var gw=p.GatewayAddresses.FirstOrDefault(g=>g.Address.AddressFamily==AddressFamily.InterNetwork);
            result.Add(new Adapter{Wired=n.NetworkInterfaceType==NetworkInterfaceType.Ethernet,Gateway=gw==null?"":gw.Address.ToString(),Name=n.Name,IP=ip.ToString(),DNS=dns==null?"202.96.128.86":dns.ToString()});
        }
        return result;
    }
    // Match the ordinal IPv4 selection in iface.go.
    internal static System.Net.IPAddress SelectIPv4(IEnumerable<System.Net.IPAddress> addresses){
        return addresses.Where(a=>a.AddressFamily==AddressFamily.InterNetwork&&!System.Net.IPAddress.IsLoopback(a)&&!a.Equals(System.Net.IPAddress.Any)&&!a.ToString().StartsWith("169.254.",StringComparison.Ordinal))
            .OrderBy(a=>a.ToString(),StringComparer.Ordinal).FirstOrDefault();
    }
    internal static Adapter Pick(Settings s) {
        var interfaces=NetworkInterface.GetAllNetworkInterfaces();var list=List(interfaces);if(s.Network.Length>0)return list.FirstOrDefault(n=>n.Name==s.Network);
        return PickAuto(list,interfaces.Any(n=>n.Name=="以太网"&&n.NetworkInterfaceType==NetworkInterfaceType.Ethernet));
    }
    internal static Adapter PickAuto(List<Adapter> list,bool hasEthernet){
        return list.FirstOrDefault(n=>n.Name=="以太网"&&n.Wired)??list.FirstOrDefault(n=>n.Wired)??(hasEthernet?null:list.FirstOrDefault());
    }
}
internal sealed class Snapshot {
    public bool Running=false,Desired=false,Installed=false; public long Since=0,Heartbeat=0; public int Drops=0,Recoveries=0; public string Version="";
    public string State="idle",Message="尚未连接",Network="";
    public string Error="",AccountVersion="",LogToken=null; public string[] Logs=new string[0];
}
internal static class ControlClient {
    static readonly object gate=new object();
    internal static Snapshot Send(string action,Settings settings=null,string token=null,int trace=0){
        lock(gate){
            if(action=="connect"&&settings!=null&&settings.Remember)
                settings=new Settings{AccountVersion=settings.AccountVersion}; // saved secrets stay with the owner
            return Exchange(action,settings,token,trace);
        }
    }
    static Snapshot Exchange(string action,Settings settings,string token,int trace=0){
        string name=App.PipeName;
        var rights=PipeAccessRights.ReadWrite|PipeAccessRights.Synchronize;
        using(var pipe=new NamedPipeClientStream(".",name,rights,PipeOptions.Asynchronous,TokenImpersonationLevel.Identification,HandleInheritability.None)) {
            pipe.Connect(1800);
            Native.VerifyServer(pipe);
            var json=new JavaScriptSerializer{MaxJsonLength=65536};
            byte[] payload=Encoding.UTF8.GetBytes(json.Serialize(new{Action=action,Settings=settings,Token=token??"",Trace=trace})+"\n");
            try{
                if(payload.Length>=65536)throw new InvalidDataException();
                if(!pipe.WriteAsync(payload,0,payload.Length).Wait(2500))throw new System.TimeoutException();
            }finally{Array.Clear(payload,0,payload.Length);}
            using(var reader=new StreamReader(pipe,new UTF8Encoding(false,true),false,4096,true)){
                var read=reader.ReadLineAsync();
                if(!read.Wait(5500))throw new System.TimeoutException();
                var reply=json.Deserialize<Snapshot>(read.Result);
                if(reply==null||String.IsNullOrEmpty(reply.Version))throw new InvalidDataException();
                if(!String.IsNullOrEmpty(reply.Error))throw new InvalidOperationException(reply.Error);
                return reply;
            }
        }
    }
}

internal static class Installer {
    internal static string Owner {get{return Path.Combine(App.Bin,"owner.sid");}}
    internal static string Executable {get{return Path.Combine(App.Bin,"lunagi-service.exe");}}
    internal static void RequireAdministrator(){
        if(!new WindowsPrincipal(WindowsIdentity.GetCurrent()).IsInRole(WindowsBuiltInRole.Administrator))
            throw new UnauthorizedAccessException("请使用当前账号的管理员权限确认");
    }
    internal static void CheckFolder(string path){
        var dir=new DirectoryInfo(path);
        if(!dir.Exists||(dir.Attributes&FileAttributes.ReparsePoint)!=0)throw new IOException("服务目录异常");
        var acl=dir.GetAccessControl();
        if(!acl.AreAccessRulesProtected||!acl.GetOwner(typeof(SecurityIdentifier)).Equals(new SecurityIdentifier("S-1-5-32-544")))
            throw new UnauthorizedAccessException("服务目录权限异常");
    }
    internal static void CheckOwner(){
        RequireAdministrator();
        CheckFolder(App.Root);CheckFolder(App.Bin);CheckFolder(App.Data);CheckFolder(Journal.Folder(true));
        if(File.ReadAllText(Owner)!=WindowsIdentity.GetCurrent().User.Value)throw new UnauthorizedAccessException("请使用安装账号确认");
        using(var key=Registry.LocalMachine.OpenSubKey(@"SYSTEM\CurrentControlSet\Services\"+App.ServiceName)){
            if(key==null||!String.Equals(key.GetValue("ImagePath") as string,"\""+Executable+"\" --service",StringComparison.OrdinalIgnoreCase))
                throw new InvalidOperationException("服务路径不符");
        }
    }
    static void SecureDirectory(string path,string owner,bool data){
        if(Directory.Exists(path)||File.Exists(path))throw new IOException("安装目录已存在，请先检查上次安装");
        var acl=new DirectorySecurity();acl.SetAccessRuleProtection(true,false);
        acl.SetOwner(new SecurityIdentifier("S-1-5-32-544"));
        var inherit=InheritanceFlags.ContainerInherit|InheritanceFlags.ObjectInherit;
        foreach(var sid in new[]{"S-1-5-18","S-1-5-32-544"})acl.AddAccessRule(new FileSystemAccessRule(new SecurityIdentifier(sid),FileSystemRights.FullControl,inherit,PropagationFlags.None,AccessControlType.Allow));
        acl.AddAccessRule(new FileSystemAccessRule(new SecurityIdentifier("S-1-5-19"),data?FileSystemRights.Modify:FileSystemRights.ReadAndExecute,inherit,PropagationFlags.None,AccessControlType.Allow));
        acl.AddAccessRule(new FileSystemAccessRule(new SecurityIdentifier(owner),FileSystemRights.ReadAndExecute,inherit,PropagationFlags.None,AccessControlType.Allow));
        Directory.CreateDirectory(path,acl);CheckFolder(path);
    }
    static void Recovery(string args){
        using(var p=Process.Start(new ProcessStartInfo(Path.Combine(Environment.SystemDirectory,"sc.exe"),args){UseShellExecute=false,CreateNoWindow=true})){
            if(!p.WaitForExit(10000)||p.ExitCode!=0)throw new IOException("服务恢复设置失败");
        }
    }
    internal static void Install(string owner) {
        RequireAdministrator();
        App.EnsureOldStopped(true);
        if(owner!=WindowsIdentity.GetCurrent().User.Value||!Native.ServiceAbsent())throw new UnauthorizedAccessException("请使用当前账号安装");
        var s=Store.Read(false);
        string revision=s.AccountVersion;
        s.OwnerSid=owner;
        s.Automatic=false;
        if(String.IsNullOrEmpty(revision))s.AccountVersion=Guid.NewGuid().ToString("D");
        SecureDirectory(App.Root,s.OwnerSid,false);
        bool registered=false;
        try{
            SecureDirectory(App.Bin,s.OwnerSid,false);SecureDirectory(App.Data,s.OwnerSid,true);SecureDirectory(Journal.Folder(true),s.OwnerSid,true);
            App.ExtractCore(App.Bin);
            File.WriteAllText(Owner,s.OwnerSid,Encoding.ASCII);
            Store.Bootstrap(s);
            Native.Install(Executable);registered=true;
            Recovery("failure "+App.ServiceName+" reset= 86400 actions= restart/5000/restart/30000/restart/60000");
            Recovery("failureflag "+App.ServiceName+" 1");
            using(var service=new ServiceController(App.ServiceName)){
                service.Start();Updater.WaitReady(service,true);
            }
            if(!String.IsNullOrEmpty(revision))Store.RetirePortable(revision);
        }catch{
            if(registered){using(var svc=new ServiceController(App.ServiceName))Updater.Stop(svc);Native.Remove();}
            Cleanup();throw;
        }
    }
    static void Cleanup(){
        // Only application-owned files in verified directories; never follow directory links.
        foreach(string dir in new[]{App.Data,Journal.Folder(true),App.Bin}){
            if(!Directory.Exists(dir))continue;
            CheckFolder(dir);
            foreach(string file in Directory.GetFiles(dir)){
                var leaf=Path.GetFileName(file);
                if(leaf=="settings.dat"||leaf=="route.dat"||leaf=="owner.sid"||leaf=="lunagi-service.exe"||leaf=="previous.exe"||
                   leaf=="previous.sha256"||leaf=="update.pending"||leaf=="next.exe"||leaf.StartsWith("events-")||leaf.EndsWith(".tmp"))File.Delete(file);
            }
            if(Directory.GetFileSystemEntries(dir).Length==0)Directory.Delete(dir);
        }
        if(Directory.GetFileSystemEntries(App.Root).Length==0)Directory.Delete(App.Root);
    }
    internal static void Remove(){
        CheckOwner();Store.RetirePortable(null);
        using(var svc=new ServiceController(App.ServiceName))Updater.Stop(svc);
        Native.Remove();Cleanup();
    }
}
internal static class Native {
    [DllImport("kernel32.dll")]static extern bool GetNamedPipeServerProcessId(Microsoft.Win32.SafeHandles.SafePipeHandle pipe,out uint pid);
    [DllImport("advapi32.dll")]static extern bool QueryServiceStatusEx(IntPtr service,int level,[Out]uint[] status,int size,out int needed);
    internal static void VerifyServer(NamedPipeClientStream pipe){
        uint pid;int needed;var status=new uint[9];
        var manager=OpenSCManager(null,null,1);var svc=OpenService(manager,App.ServiceName,4);
        try{
            if(svc==IntPtr.Zero||!GetNamedPipeServerProcessId(pipe.SafePipeHandle,out pid)||pid==0||
                !QueryServiceStatusEx(svc,0,status,36,out needed)||status[7]!=pid)throw new UnauthorizedAccessException();
        }finally{if(svc!=IntPtr.Zero)CloseServiceHandle(svc);if(manager!=IntPtr.Zero)CloseServiceHandle(manager);}
    }
    [DllImport("advapi32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern IntPtr OpenSCManager(string machine,string database,uint access);
    [DllImport("advapi32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern IntPtr OpenService(IntPtr manager,string name,uint access);
    [DllImport("advapi32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern IntPtr CreateService(IntPtr manager,string name,string display,uint access,uint type,uint start,uint error,string binary,string group,IntPtr tag,string dependencies,string account,string password);
    [DllImport("advapi32.dll",SetLastError=true)]static extern bool DeleteService(IntPtr service);
    [DllImport("advapi32.dll")]static extern bool CloseServiceHandle(IntPtr handle);
    internal static bool ServiceAbsent(){
        var manager=OpenSCManager(null,null,1);
        if(manager==IntPtr.Zero)return false;
        try{
            var handle=OpenService(manager,App.ServiceName,4);
            if(handle==IntPtr.Zero)return Marshal.GetLastWin32Error()==1060;
            CloseServiceHandle(handle);return false;
        }finally{CloseServiceHandle(manager);}
    }
    internal static void Install(string exe) {
        var manager=OpenSCManager(null,null,3);if(manager==IntPtr.Zero)throw new Win32Exception(Marshal.GetLastWin32Error());
        IntPtr service=IntPtr.Zero;
        try{string binary="\""+exe+"\" --service";
            service=CreateService(manager,App.ServiceName,"Lunagi · 月澜校园网服务",0xF01FF,0x10,2,1,binary,null,IntPtr.Zero,"Tcpip\0\0","NT AUTHORITY\\LocalService",null);
            if(service==IntPtr.Zero)throw new Win32Exception(Marshal.GetLastWin32Error());
        }finally{if(service!=IntPtr.Zero)CloseServiceHandle(service);CloseServiceHandle(manager);}
    }
    internal static void Remove(){var manager=OpenSCManager(null,null,1);var service=OpenService(manager,App.ServiceName,0x10000);try{if(service==IntPtr.Zero||!DeleteService(service))throw new Win32Exception(Marshal.GetLastWin32Error());}finally{if(service!=IntPtr.Zero)CloseServiceHandle(service);if(manager!=IntPtr.Zero)CloseServiceHandle(manager);}}
}

