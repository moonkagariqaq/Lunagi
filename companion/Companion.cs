using System;
using System.IO;
using System.Linq;
using System.Net.NetworkInformation;
using System.Net.Sockets;
using System.Reflection;
using System.Security.Cryptography;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using Microsoft.Win32;

class Companion:Window {
    const string Exe="673492554e4c3726ccfdb1e10aade0ddcc7e8d84b351794b034ca573a9e2c1a6";
    const string Zip="d561b7ea719ef3491bda5876f18ca79cde546c16f69cd217791495ac7a5e6e80";
    readonly StackPanel body=new StackPanel();
    readonly Grid root=new Grid();
    readonly string[] themes={"月澜","晨汐","暮樱"};
    int theme;
    string result="选择 Lunagi 的 EXE 或 ZIP，核对是否匹配 v3.1.1 公开样本。只读取文件，不会运行或上传。";
    string hash="";
    bool reading;
    Brush ColorOf(string hex){return (Brush)new BrushConverter().ConvertFromString(hex);}
    Brush Ink {get{return ColorOf(theme==0?"#F3F4FF":"#192840");}}
    Brush Muted {get{return ColorOf(theme==0?"#CCD3ED":"#4A5871");}}
    Brush Accent {get{return ColorOf(new[]{"#6653DC","#007566","#B32460"}[theme]);}}
    TextBlock Text(string s,int n,Brush b,bool bold=false){
        var t=new TextBlock{Text=s,FontSize=n,Foreground=b,TextWrapping=TextWrapping.Wrap,Margin=new Thickness(0,5,0,5),FontWeight=bold?FontWeights.SemiBold:FontWeights.Normal};
        body.Children.Add(t);return t;
    }
    Button ActionButton(string label,Action click,bool primary=false){
        var shell=new FrameworkElementFactory(typeof(Border));
        shell.SetValue(Border.CornerRadiusProperty,new CornerRadius(14));
        shell.SetValue(Border.BackgroundProperty,new TemplateBindingExtension(Button.BackgroundProperty));
        var child=new FrameworkElementFactory(typeof(ContentPresenter));
        child.SetValue(HorizontalAlignmentProperty,HorizontalAlignment.Center);
        child.SetValue(VerticalAlignmentProperty,VerticalAlignment.Center);
        shell.AppendChild(child);
        var b=new Button{Template=new ControlTemplate(typeof(Button)){VisualTree=shell},Height=43,Margin=new Thickness(0,5,0,5),FontSize=14,Content=label,Cursor=System.Windows.Input.Cursors.Hand,Foreground=primary?Brushes.White:Ink,Background=primary?Accent:ColorOf(theme==0?"#30FFFFFF":"#140F223B")};
        b.MouseEnter+=delegate{b.Opacity=.79;};b.MouseLeave+=delegate{b.Opacity=1;};
        b.Click+=delegate{try{click();}catch{MessageBox.Show("操作未完成，请检查 Windows 设置。");}};
        body.Children.Add(b);return b;
    }
    static string Digest(string path){
        using(var f=File.OpenRead(path))using(var sha=SHA256.Create())
            return BitConverter.ToString(sha.ComputeHash(f)).Replace("-","").ToLowerInvariant();
    }
    static string Verdict(string h){
        if(h==Exe||h==Zip)return "匹配 v3.1.1 公开"+(h==Exe?" EXE":" ZIP")+"。微软维持恶意软件检测，请暂停使用和转发。";
        return "与已知 v3.1.1 文件不匹配。安全性未知，请另行核实来源。";
    }
    async void Pick(){
        var dlg=new OpenFileDialog{Filter="Lunagi 文件|*.exe;*.zip",CheckFileExists=true};
        if(dlg.ShowDialog(this)!=true)return;
        reading=true;result="正在计算 SHA-256…";hash="";Draw();
        try{
            string path=dlg.FileName;
            if(path.StartsWith(@"\\")||new DriveInfo(Path.GetPathRoot(path)).DriveType==DriveType.Network)throw new IOException();
            hash=await Task.Run(()=>Digest(path));result=Verdict(hash);
        }catch{result="读取失败。请选择可访问的本地文件，不要恢复被隔离的文件。";}
        finally{reading=false;Draw();}
    }
    void Draw(){
        body.Children.Clear();
        root.Background=new ImageBrush(photo){Stretch=Stretch.UniformToFill};
        panel.Background=ColorOf(theme==0?"#F0202345":"#F4FFFFFF");
        Text("本机网络",14,Muted,true);
        try{
            var active=NetworkInterface.GetAllNetworkInterfaces().Where(n=>n.NetworkInterfaceType!=NetworkInterfaceType.Loopback&&n.NetworkInterfaceType!=NetworkInterfaceType.Tunnel&&n.OperationalStatus==OperationalStatus.Up).Select(n=>n.GetIPProperties()).ToList();
            bool ip=active.Any(p=>p.UnicastAddresses.Any(u=>u.Address.AddressFamily==AddressFamily.InterNetwork&&!u.Address.ToString().StartsWith("169.254.")&&!System.Net.IPAddress.IsLoopback(u.Address)));
            bool gateway=active.Any(p=>p.GatewayAddresses.Any(g=>g.Address.AddressFamily==AddressFamily.InterNetwork));
            bool dns=active.Any(p=>p.DnsAddresses.Count>0);
            Text(active.Count==0?"没有活动网卡":!ip?"未获得可用 IPv4":!gateway?"未发现 IPv4 网关":!dns?"未发现 DNS 配置":"已检测到网络配置",24,Ink,true);
            Text("活动网卡 "+active.Count+"   ·   IPv4 "+(ip?"有":"无")+"   ·   网关 "+(gateway?"有":"无")+"   ·   DNS "+(dns?"有":"无"),13,Muted);
        }catch{Text("暂时无法读取网络配置",18,Ink);}
        Text("仅汇总本机配置，可能包含虚拟网卡。未验证外网或校园网登录状态。此版不提供认证。",13,Muted);
        ActionButton("打开 Windows 网络设置",()=>System.Diagnostics.Process.Start(new System.Diagnostics.ProcessStartInfo("ms-settings:network-status"){UseShellExecute=true}),true);
        ActionButton("刷新本机状态",Draw);
        Text("发行文件核对",16,Ink,true).Margin=new Thickness(0,18,0,6);
        Text(result,14,Muted);
        ActionButton(reading?"读取中…":"选择本地文件",Pick).IsEnabled=!reading;
        if(hash!=""){
            Text(hash,12,Muted).FontFamily=new FontFamily("Consolas");
            ActionButton("复制 SHA-256",()=>Clipboard.SetText(hash));
        }
        ActionButton("主题  ·  "+themes[theme]+"     ↻",()=>{theme=(theme+1)%3;Draw();});
    }
    readonly Border panel=new Border{CornerRadius=new CornerRadius(24),Margin=new Thickness(18,110,18,18),Padding=new Thickness(22,15,22,15)};
    readonly BitmapImage photo=new BitmapImage();
    Companion(){
        Title="Lunagi · 本机助手";Width=436;Height=Math.Min(766,SystemParameters.WorkArea.Height);WindowStartupLocation=WindowStartupLocation.CenterScreen;
        FontFamily=new FontFamily("Microsoft YaHei UI");
        using(var f=Assembly.GetExecutingAssembly().GetManifestResourceStream("lake.jpg")){
            photo.BeginInit();photo.StreamSource=f;photo.CacheOption=BitmapCacheOption.OnLoad;photo.DecodePixelWidth=800;photo.EndInit();photo.Freeze();
        }
        Content=root;
        root.Children.Add(new Border{Background=new LinearGradientBrush(Colors.MidnightBlue,Colors.Transparent,90),Height=170,VerticalAlignment=VerticalAlignment.Top,Opacity=.75});
        root.Children.Add(new TextBlock{Text="Lunagi",FontSize=27,FontWeight=FontWeights.Bold,Foreground=Brushes.White,Margin=new Thickness(32,30,0,0)});
        panel.Child=new ScrollViewer{Content=body,VerticalScrollBarVisibility=ScrollBarVisibility.Auto};
        root.Children.Add(panel);Draw();
    }
    [STAThread] static int Main(string[] args){
        var app=new Application();var w=new Companion();
        if(args.Length==2&&args[0]=="--test"){
            if(Digest(args[1])!=Zip)return 4;
            var names=Assembly.GetExecutingAssembly().GetManifestResourceNames();
            if(names.Length!=1||names[0]!="lake.jpg")return 5;
            if(Verdict("x").Contains("匹配 v3")||!Verdict(Exe).Contains("暂停")||!Verdict(Zip).Contains("暂停"))return 2;
            for(int i=0;i<3;i++){w.theme=i;w.Draw();if(w.body.Children.Count<8)return 3;}
            return 0;
        }
        app.Run(w);return 0;
    }
}

