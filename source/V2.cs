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

internal static class Journal {
    internal static string Folder(bool machine){return machine?Path.Combine(App.Root,"Diagnostics"):Store.LocalRoot;}
    internal static Settings Restore(bool machine){
        var b=File.ReadAllBytes(Path.Combine(Folder(machine),"route.dat"));
        return App.Json.Deserialize<Settings>(Encoding.UTF8.GetString(ProtectedData.Unprotect(b,null,machine?DataProtectionScope.LocalMachine:DataProtectionScope.CurrentUser)));
    }
    const int DetailMax=256*1024,ExportMax=512*1024;
    internal static void Gui(int trace,bool connect,string phase,long elapsed){
        if(trace<=0)return;
        try{
            Directory.CreateDirectory(Store.LocalRoot);
            string file=Path.Combine(Store.LocalRoot,"detail-gui.log");
            string line=DateTime.Now.ToString("yyyy-MM-dd HH:mm:ss.fff",System.Globalization.CultureInfo.InvariantCulture)+" gui command="+(connect?"connect":"disconnect")+" trace="+trace+" phase="+phase+" elapsed_ms="+elapsed+"\r\n";
            if(File.Exists(file)&&new FileInfo(file).Length+Encoding.UTF8.GetByteCount(line)>DetailMax){if(File.Exists(file+".1"))File.Delete(file+".1"); File.Move(file,file+".1");}
            File.AppendAllText(file,line,new UTF8Encoding(false));
        }catch(IOException){}catch(UnauthorizedAccessException){}catch(System.Security.SecurityException){}
    }
    static void Tail(System.Collections.Generic.List<string> lines,string name,int limit){
        try{
            using(var f=new FileStream(name,FileMode.Open,FileAccess.Read,FileShare.ReadWrite|FileShare.Delete)){
                long start=Math.Max(0,f.Length-limit);
                f.Position=start;
                byte[] b=new byte[(int)Math.Min(limit,f.Length-start)];int got=0,n;
                while(got<b.Length&&(n=f.Read(b,got,b.Length-got))>0)got+=n;
                string[] rows=Encoding.UTF8.GetString(b,0,got).Split('\n');
                for(int i=start==0?0:1;i<rows.Length;i++){string s=rows[i].TrimEnd('\r');if(s.Length>=19&&s.Length<=1500&&s[4]=='-'&&s[7]=='-'&&s[13]==':'&&s[16]==':')lines.Add(s);}
            }
        }catch(IOException){}catch(UnauthorizedAccessException){}
    }
    internal static string Report(bool machine){
        return BuildReport(Folder(machine),Store.LocalRoot);
    }
    internal static string BuildReport(string backendFolder,string guiFolder){
        var lines=new System.Collections.Generic.List<string>();
        foreach(string n in new[]{"detail-service.log","detail-service.log.1"})Tail(lines,Path.Combine(backendFolder,n),DetailMax);
        foreach(string n in new[]{"detail-gui.log","detail-gui.log.1"})Tail(lines,Path.Combine(guiFolder,n),DetailMax);
        try{foreach(var f in Directory.GetFiles(backendFolder,"events-????????.txt").OrderByDescending(x=>x,StringComparer.Ordinal).Take(14)){Tail(lines,f,64*1024);Tail(lines,f+".1",32*1024);}}catch(IOException){}catch(UnauthorizedAccessException){}
        if(lines.Count==0)return "暂无历史记录";
        var result=new StringBuilder();int bytes=0;
        foreach(var line in lines.OrderByDescending(x=>x,StringComparer.Ordinal)){int n=Encoding.UTF8.GetByteCount(line)+2;if(bytes+n>ExportMax)break;bytes+=n;result.Append(line).Append("\r\n");}
        return result.ToString();
    }
}

internal static class Updater {
    static string Previous {get{return Path.Combine(App.Bin,"previous.exe");}}
    static string Digest {get{return Path.Combine(App.Bin,"previous.sha256");}}
    static string Pending {get{return Path.Combine(App.Bin,"update.pending");}}
    static string Stage {get{return Path.Combine(App.Bin,"next.exe");}}
    static string Hash(string file){
        using(var sha=SHA256.Create())using(var s=File.OpenRead(file))return BitConverter.ToString(sha.ComputeHash(s));
    }
    internal static void Stop(ServiceController svc){
        svc.Refresh();
        if(svc.Status!=ServiceControllerStatus.Stopped){
            if(svc.Status!=ServiceControllerStatus.StopPending)svc.Stop();
            svc.WaitForStatus(ServiceControllerStatus.Stopped,TimeSpan.FromSeconds(40));
        }
    }
    // Control-plane health only. Offline, externally connected or intentionally stopped
    // sessions are not grounds to install a different binary.
    internal static void WaitReady(ServiceController svc,bool match){
        svc.WaitForStatus(ServiceControllerStatus.Running,TimeSpan.FromSeconds(25));
        var s=ControlClient.Send("status");
        if(!s.Installed||String.IsNullOrEmpty(s.Version)||match&&s.Version!=App.Release)throw new IOException("后台接口验证失败");
    }
    static void Record(string path,string value){
        string stage=path+".tmp";
        using(var f=new FileStream(stage,FileMode.Create,FileAccess.Write,FileShare.None)){
            var b=Encoding.ASCII.GetBytes(value);
            f.Write(b,0,b.Length);f.Flush(true);
        }
        if(File.Exists(path))File.Replace(stage,path,null);else File.Move(stage,path);
    }
    static void Recover(ServiceController svc){
        string hash=File.ReadAllText(Digest);
        if(Hash(Previous)!=hash||File.Exists(Pending)&&File.ReadAllText(Pending)!=hash)throw new IOException("备份校验失败");
        Record(Pending,hash);Stop(svc);
        File.Copy(Previous,Stage,true);
        if(Hash(Stage)!=hash)throw new IOException("恢复文件校验失败");
        File.Replace(Stage,Installer.Executable,null);
        svc.Start();WaitReady(svc,false);
        File.Delete(Pending);
    }
    internal static bool IsForward(string oldVersion,string next){
        const string prefix="minimal-";int a,b;
        return oldVersion!=null&&next!=null&&oldVersion.StartsWith(prefix,StringComparison.Ordinal)&&next.StartsWith(prefix,StringComparison.Ordinal)
            &&Int32.TryParse(oldVersion.Substring(prefix.Length),System.Globalization.NumberStyles.None,System.Globalization.CultureInfo.InvariantCulture,out a)
            &&Int32.TryParse(next.Substring(prefix.Length),System.Globalization.NumberStyles.None,System.Globalization.CultureInfo.InvariantCulture,out b)&&a<b;
    }
    internal static bool ShouldOffer(){
        if(File.Exists(Pending))return false;
        using(var src=typeof(App).Assembly.GetManifestResourceStream("campus-core"))
        using(var h=SHA256.Create())if(src==null||BitConverter.ToString(h.ComputeHash(src))==Hash(Installer.Executable))return false;
        var state=ControlClient.Send("status");return state.Installed&&IsForward(state.Version,App.Release);
    }
    internal static int Run(bool rollback,bool forwardOnly=false){
        try{
            Installer.CheckOwner();if(forwardOnly&&!ShouldOffer())return 0;App.EnsureOldStopped(true);
            using(var svc=new ServiceController(App.ServiceName)){
                if(rollback||File.Exists(Pending)){Recover(svc);return 0;}
                string current=Installer.Executable;
                using(var source=typeof(App).Assembly.GetManifestResourceStream("campus-core")){
                    if(source==null)throw new IOException("未找到新后台");
                    using(var stage=new FileStream(Stage,FileMode.Create,FileAccess.Write,FileShare.None)){
                        source.CopyTo(stage);stage.Flush(true);
                    }
                    using(var h=SHA256.Create()){
                        source.Position=0;
                        if(Hash(Stage)!=BitConverter.ToString(h.ComputeHash(source)))throw new IOException("新后台校验失败");
                    }
                }
                string hash=Hash(current);
                if(hash==Hash(Stage)){
                    File.Delete(Stage);
                    if(svc.Status==ServiceControllerStatus.Stopped)svc.Start();
                    WaitReady(svc,true);return 0;
                }
                File.Copy(current,Previous,true);
                if(Hash(Previous)!=hash)throw new IOException("备份失败");
                Record(Digest,hash);Record(Pending,hash);
                try{
                    Stop(svc);File.Replace(Stage,current,null);svc.Start();WaitReady(svc,true);
                    File.Delete(Pending);return 0;
                }catch{Recover(svc);throw new IOException("未能更新，已恢复原后台");}
            }
        }catch(Exception e){MessageBox.Show("后台操作未完成："+e.Message,"Lunagi");return 1;}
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
    internal static string Inspect(string adapter){
        string internet="未确认",dns="未确认";
        try{
            ServicePointManager.SecurityProtocol=SecurityProtocolType.Tls12;var req=(HttpWebRequest)WebRequest.Create("https://connectivitycheck.platform.hicloud.com/generate_204");
            req.Proxy=null;
            var nic=Adapter.Pick(new Settings{Network=adapter});
            if(nic==null)throw new IOException();
            req.KeepAlive=false;req.ConnectionGroupName="Lunagi."+nic.IP;
            req.ServicePoint.BindIPEndPointDelegate=delegate(ServicePoint sp,IPEndPoint remote,int count){
                if(count>0||remote.AddressFamily!=System.Net.Sockets.AddressFamily.InterNetwork)throw new IOException();
                return new IPEndPoint(IPAddress.Parse(nic.IP),0);
            };
            req.Timeout=4500;req.ReadWriteTimeout=4000;req.AllowAutoRedirect=false;
            using(var r=(HttpWebResponse)req.GetResponse()){
                if(r.StatusCode==HttpStatusCode.NoContent)internet="可用";
            }
        }catch{}
        try{var t=Dns.GetHostAddressesAsync("www.microsoft.com");if(t.Wait(3000)&&t.Result.Length>0)dns="正常";}catch{}
        return "网卡直连  "+internet+"   系统 DNS  "+dns+"       热点  "+Hotspot()+"\nClash 内核  "+(Running("verge-mihomo","mihomo","clash","clash-meta")?"运行中":"未检测到")+"       AdGuard Home  "+(Running("AdGuardHome")?"运行中":"未检测到");
    }
}
