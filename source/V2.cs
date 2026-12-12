using System;
using System.Diagnostics;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.IO;
using System.Linq;
using System.Net;
using System.Net.NetworkInformation;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.ServiceProcess;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using System.Windows.Forms;
using Microsoft.Win32;

internal sealed class Journal {
    internal long Since,Beat;
    int drops,recovered;
    DateTime day;
    string last="";
    long lost;
    readonly string folder;
    internal static string Folder(bool machine){
        return machine?Path.Combine(App.Root,"Diagnostics"):Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"CampusLink");
    }
    internal Journal(bool machine,string testDirectory=null){folder=testDirectory??Folder(machine);}
    string FileName(){return Path.Combine(folder,"events-"+day.ToString("yyyyMMdd")+".txt");}
    void Roll(){
        if(day==DateTime.Today)return;
        day=DateTime.Today;drops=recovered=0;
        try{
            Directory.CreateDirectory(folder);
            foreach(string f in Directory.GetFiles(folder,"events-????????.txt")){
                DateTime d;
                if(DateTime.TryParseExact(Path.GetFileNameWithoutExtension(f).Substring(7),"yyyyMMdd",null,System.Globalization.DateTimeStyles.None,out d)&&d<day.AddDays(-13))File.Delete(f);
            }
            if(File.Exists(FileName()))foreach(var line in File.ReadLines(FileName())){
                if(line.EndsWith("连接中断"))drops++;
                if(line.Contains("自动恢复"))recovered++;
            }
        }catch{}
    }
    internal int Today(bool ok){Roll();return ok?recovered:drops;}
    internal void Event(string kind){
        Roll();if(last==kind)return;
        last=kind;long now=DateTime.UtcNow.Ticks;
        if(kind=="online"){
            if(Since==0)Since=now;
            if(lost>0){recovered++;Write("自动恢复 · 中断 "+Math.Max(0,(now-lost)/TimeSpan.TicksPerSecond)+" 秒");lost=0;}
            else Write("认证在线");
            return;
        }
        if(kind=="checking"){Write("心跳未响应，等待复查");return;}
        if(kind=="idle"){lost=0;Write("手动断开");}
        else if(Since!=0){lost=now;drops++;Write("连接中断");}
        Since=Beat=0;
        switch(kind){
            case "external":Write("网络可用，本机尚未认证");break;
            case "error":Write("认证或网络异常");break;
            case "rejected":Write("服务器拒绝登录，已暂停");lost=0;break;
            case "waiting":Write("等待网络或重试");break;
            case "connecting":Write("正在连接");break;
        }
    }
    void Write(string text){
        try{File.AppendAllText(FileName(),DateTime.Now.ToString("yyyy-MM-dd HH:mm:ss")+"   "+text+Environment.NewLine,Encoding.UTF8);}catch{}
    }
    internal void Remember(Settings s){
        try{
            Directory.CreateDirectory(folder);
            var route=new Settings{Network=s.Network,Portal=s.Portal,Smart=s.Smart,AutoPortalIP=s.AutoPortalIP};
            byte[] b=Encoding.UTF8.GetBytes(App.Json.Serialize(route));
            File.WriteAllBytes(Path.Combine(folder,"route.dat"),ProtectedData.Protect(b,null,DataProtectionScope.LocalMachine));
        }catch{}
    }
    internal static Settings Restore(bool machine){
        var b=File.ReadAllBytes(Path.Combine(Folder(machine),"route.dat"));
        return App.Json.Deserialize<Settings>(Encoding.UTF8.GetString(ProtectedData.Unprotect(b,null,DataProtectionScope.LocalMachine)));
    }
    internal static string Report(bool machine){
        var result=new StringBuilder();
        try{
            foreach(var f in Directory.GetFiles(Folder(machine),"events-????????.txt").OrderByDescending(x=>x).Take(14)){
                foreach(var line in File.ReadAllLines(f).Reverse().Take(1500)) result.AppendLine(line);
            }
        }catch{}
        return result.Length==0?"暂无 2.0 历史记录":result.ToString();
    }
}

internal static class Updater {
    static string Hash(string file){
        using(var sha=SHA256.Create())using(var s=File.OpenRead(file))return BitConverter.ToString(sha.ComputeHash(s));
    }
    static void Stop(ServiceController svc){
        svc.Refresh();
        if(svc.Status!=ServiceControllerStatus.Stopped){
            if(svc.Status!=ServiceControllerStatus.StopPending)svc.Stop();
            svc.WaitForStatus(ServiceControllerStatus.Stopped,TimeSpan.FromSeconds(60));
        }
    }
    static bool Online(ServiceController svc){
        svc.Refresh();
        if(svc.Status==ServiceControllerStatus.Stopped)svc.Start();
        svc.WaitForStatus(ServiceControllerStatus.Running,TimeSpan.FromSeconds(30));
        for(int i=0;i<50;i++){
            try{
                Snapshot s=ControlClient.Send("status");
                if(s.State=="online"&&s.Running&&s.Desired)return true;
                if(!s.Desired)return false;
            }catch{}
            Thread.Sleep(1800);
        }
        return false;
    }
    internal static void Swap(string from,string to,string backup){
        var hash=Hash(from);
        for(int i=0;;i++){
            try{File.Replace(from,to,backup);break;}
            catch(IOException){if(i>=60)throw;Thread.Sleep(250);}
        }
        if(Hash(to)!=hash)throw new IOException("文件校验失败");
    }
    static void Receipt(string info){
        try{File.AppendAllText(Path.Combine(App.Bin,"update-v2.txt"),DateTime.Now.ToString("s")+" "+info+Environment.NewLine,Encoding.UTF8);}catch{}
    }
    internal static int Run(bool guided=true){
        using(var guard=new Mutex(false,@"Global\CampusLink.Update.2")){
            if(!guard.WaitOne(0))return 3;
            try{return Update(guided);}finally{guard.ReleaseMutex();}
        }
    }
    static int Update(bool guided){
        using(var svc=new ServiceController(App.ServiceName)){
            string root=Path.Combine(App.Bin,"backup-"+Guid.NewGuid().ToString("N"));
            string[] names={"CampusLink.exe","campus-core.exe"};
            bool stopped=false;
            try{
                var before=ControlClient.Send("status");
                if(!String.IsNullOrEmpty(before.Version)&&before.Version!="2.0.0"&&before.Version!="2.0.1"&&before.Version!="2.1.0")throw new Exception("后台已提供版本标识，跳过旧版迁移。");
                if(!before.Desired||before.State!="online"||!Store.Read(true).Automatic)
                    throw new Exception("更新要求旧版已在线并已启用开机自动连接，以便验证恢复。");
                Installer.SecureJournal(File.ReadAllText(Path.Combine(App.Bin,"owner.sid")).Trim());
                var stage=Directory.CreateDirectory(Path.Combine(root,"next")).FullName;
                string exe=System.Reflection.Assembly.GetExecutingAssembly().Location;
                File.Copy(exe,Path.Combine(stage,names[0]));
                App.ExtractCore(stage);
                foreach(var name in names){
                    string old=Path.Combine(App.Bin,name);
                    File.Copy(old,Path.Combine(root,name));
                    if(Hash(old)!=Hash(Path.Combine(root,name)))throw new Exception("备份校验失败");
                }
                Receipt("backup "+root);stopped=true;Stop(svc);
                foreach(var name in names)Swap(Path.Combine(stage,name),Path.Combine(App.Bin,name),null);
                if(!Online(svc)||ControlClient.Send("status").Version!="2.1.1")throw new Exception("新版未确认在线");
                Receipt("2.1.1 online");
                return 0;
            }catch(Exception e){
                string message=e.Message;
                if(stopped)try{
                    Stop(svc);
                    foreach(var name in names){
                        string old=Path.Combine(root,name),target=Path.Combine(App.Bin,name);
                        if(!File.Exists(target))File.Copy(old,target);
                        else if(Hash(old)!=Hash(target)){File.Copy(old,old+".restore");Swap(old+".restore",target,null);}
                    }
                    message+=Online(svc)?"\n已恢复旧版并确认在线。":"\n已恢复旧版，尚未确认在线。";
                }catch(Exception err){message+="\n回退未完成 "+err.Message+"\n备份目录 "+root;}
                Receipt(message);if(guided)MessageBox.Show(message,"CampusLink 更新未完成");return 1;
            }
        }
    }
}

internal sealed partial class MainWindow {
    static string Hotspot(){
        try{
            const string code="$p=[Windows.Networking.Connectivity.NetworkInformation,Windows.Networking.Connectivity,ContentType=WindowsRuntime]::GetInternetConnectionProfile();[Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime]::CreateFromConnectionProfile($p).TetheringOperationalState.ToString()";
            using(var p=Process.Start(new ProcessStartInfo(Path.Combine(Environment.SystemDirectory,@"WindowsPowerShell\v1.0\powershell.exe"),"-NoProfile -NonInteractive -EncodedCommand "+Convert.ToBase64String(Encoding.Unicode.GetBytes(code))){UseShellExecute=false,RedirectStandardOutput=true,CreateNoWindow=true})){
                if(!p.WaitForExit(4500)){p.Kill();return "无法读取";}
                string s=p.StandardOutput.ReadToEnd().Trim();return s=="On"?"已开启":s=="Off"?"已关闭":"无法读取";
            }
        }catch{return "无法读取";}
    }
    static bool Running(params string[] names){
        foreach(string name in names){
            var ps=Process.GetProcessesByName(name);
            foreach(var p in ps)p.Dispose();
            if(ps.Length>0)return true;
        }
        return false;
    }
    internal static string Inspect(){
        string internet="未确认",dns="未确认";
        try{
            ServicePointManager.SecurityProtocol=SecurityProtocolType.Tls12;var req=(HttpWebRequest)WebRequest.Create("https://connectivitycheck.platform.hicloud.com/generate_204");
            req.Timeout=4500;req.ReadWriteTimeout=4000;req.AllowAutoRedirect=false;
            using(var r=(HttpWebResponse)req.GetResponse()){
                if(r.StatusCode==HttpStatusCode.NoContent)internet="可用";
            }
        }catch{}
        try{var t=Dns.GetHostAddressesAsync("www.microsoft.com");if(t.Wait(3000)&&t.Result.Length>0)dns="正常";}catch{}
        return "互联网  "+internet+"       DNS  "+dns+"       热点  "+Hotspot()+"\nClash 内核  "+(Running("verge-mihomo","mihomo","clash","clash-meta")?"运行中":"未检测到")+"       AdGuard Home  "+(Running("AdGuardHome")?"运行中":"未检测到");
    }
    internal static string Route(string raw,int mode,string wan){
        Uri uri;
        if(!Uri.TryCreate(raw.Trim(),UriKind.Absolute,out uri)||(uri.Scheme!="http"&&uri.Scheme!="https")||uri.UserInfo.Length>0)throw new Exception("认证入口地址无效");
        var query=System.Web.HttpUtility.ParseQueryString(uri.Query);
        query.Remove("wlanuserip");
        if(mode==1){
            IPAddress ip;
            if(!IPAddress.TryParse(wan.Trim(),out ip)||ip.AddressFamily!=System.Net.Sockets.AddressFamily.InterNetwork||ip.ToString()!=wan.Trim()||IPAddress.IsLoopback(ip)||ip.GetAddressBytes()[0]>=224||ip.GetAddressBytes()[0]==0||wan.Trim().StartsWith("169.254."))throw new Exception("请填写路由器校园网侧的 IPv4 地址");
            query["wlanuserip"]=ip.ToString();
        }
        return new UriBuilder(uri){Query=query.ToString()}.Uri.AbsoluteUri;
    }
}
