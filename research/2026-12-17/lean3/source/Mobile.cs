using System;
using System.IO;
using System.Linq;
using System.Reflection;
using System.Diagnostics;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Media.Animation;
using System.Windows.Media.Effects;
using System.Windows.Threading;
using System.Windows.Markup;
using System.Windows.Automation;
using Microsoft.Win32;
using Forms=System.Windows.Forms;
using D=System.Drawing;
using Path=System.IO.Path;

internal sealed partial class MainWindow:Window {
    readonly bool demo;
    readonly string prefs=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Lunagi-Single","appearance.txt");
    Settings cfg;
    Snapshot snap=new Snapshot();
    Forms.NotifyIcon tray;
    bool quit,busy,polling,dark,follow=true,remember,installed,alerted;
    DateTime failed;
    string page="",photo="lake.jpg",theme="系统",custom="#007470",note="";
    int material=2;
    double zoom=1,blur=32,tint=.82,x=.5,y=.5;
    Brush ink,muted,card,soft,accent,highlight;
    Color sample;
    readonly Canvas skyArt=new Canvas{IsHitTestVisible=false};
    readonly Grid frame=new Grid(),surface=new Grid(),wall=new Grid();
    readonly Border wash=new Border(),panel=new Border(),toast=new Border();
    readonly StackPanel body=new StackPanel();
    readonly ScrollViewer scroll=new ScrollViewer{VerticalScrollBarVisibility=ScrollBarVisibility.Hidden,HorizontalScrollBarVisibility=ScrollBarVisibility.Disabled,PanningMode=PanningMode.VerticalOnly};

    readonly TextBlock message=new TextBlock();
    TextBlock elapsed;
    BitmapSource image;
    readonly DispatcherTimer tick=new DispatcherTimer{Interval=TimeSpan.FromSeconds(1)},hide=new DispatcherTimer{Interval=TimeSpan.FromSeconds(3)};
    readonly TextBox user=new TextBox();
    readonly PasswordBox pass=new PasswordBox();
    class Uniform:System.Windows.Controls.Primitives.UniformGrid{public Uniform(){Rows=1;}}
    static Brush Paint(string hex){return new SolidColorBrush((Color)ColorConverter.ConvertFromString(hex));}
    static Thickness Gap(double y=8){return new Thickness(0,y,0,0);}
    static BitmapSource ReadPhoto(string name){
        bool builtin=new[]{"lake.jpg","forest.jpg","beach.jpg","Mark.png"}.Contains(name);
        if(!builtin&&(name.StartsWith(@"\\")||!Path.IsPathRooted(name)||new DriveInfo(Path.GetPathRoot(name)).DriveType==DriveType.Network))throw new IOException();
        using(var stream=builtin?Assembly.GetExecutingAssembly().GetManifestResourceStream(name):File.OpenRead(name)){
            var bmp=new BitmapImage();bmp.BeginInit();bmp.CacheOption=BitmapCacheOption.OnLoad;bmp.StreamSource=stream;
            if(!builtin)bmp.DecodePixelWidth=1280;
            bmp.EndInit();bmp.Freeze();return bmp;
        }
    }
    void LoadPhoto(string name){
        var next=ReadPhoto(name);
        var cropped=new CroppedBitmap(next,new Int32Rect(Math.Max(0,(next.PixelWidth-(int)(next.PixelHeight*.626))/2),0,Math.Min(next.PixelWidth,Math.Max(1,(int)(next.PixelHeight*.626))),next.PixelHeight));
        var scaled=new TransformedBitmap(cropped,new ScaleTransform(128.0/cropped.PixelWidth,128.0/cropped.PixelHeight));
        var pixels=new FormatConvertedBitmap(scaled,PixelFormats.Bgra32,null,0);
        var bytes=new byte[128*128*4];pixels.CopyPixels(bytes,512,0);
        var c=Accent(bytes);sample=Color.FromRgb(c.R,c.G,c.B);
        photo=name;image=next;
    }
    bool Moon {get{return photo=="lake.jpg"&&!follow&&custom=="#6653DC"&&dark;}}
    void Preset(int i){
        LoadPhoto("lake.jpg");theme=i==1?"深色":"浅色";custom=new[]{"#00816F","#6653DC","#CA2964"}[i];
        follow=false;material=3;tint=i==1?.66:.77;blur=30;zoom=1;x=y=.5;Palette();
    }
    readonly ImageBrush wallpaper=new ImageBrush{Stretch=Stretch.Fill};
    void Crop(){
        double w=image.PixelWidth,h=image.PixelHeight,scale=Math.Max(426/w,680/h)*zoom;
        wallpaper.Viewbox=new Rect((1-426/scale/w)*x,(1-680/scale/h)*y,426/scale/w,680/scale/h);
    }
    void Backdrop(){
        wallpaper.ImageSource=image;wall.Background=wallpaper;Crop();
        wash.Background=Paint(dark?"#48041423":"#07061720");
        if(Moon||(!follow&&photo=="lake.jpg"&&custom=="#CA2964")){
            var sky=new LinearGradientBrush(((SolidColorBrush)Paint(Moon?"#EC101D62":"#995C368C")).Color,((SolidColorBrush)Paint(Moon?"#68352264":"#55FF965C")).Color,90);
            sky.GradientStops.Add(new GradientStop(((SolidColorBrush)Paint(Moon?"#AA273C9C":"#91FE9DAA")).Color,.27));wash.Background=sky;
        }
        skyArt.Visibility=Moon?Visibility.Visible:Visibility.Collapsed;
        var shadow=new VisualBrush(wall){ViewboxUnits=BrushMappingMode.Absolute,Viewbox=new Rect(0,panel.Margin.Top-18,426,680-panel.Margin.Top+18),Stretch=Stretch.Fill};
        surface.Background=new SolidColorBrush(Color.FromArgb((byte)(255*(material==1?1:tint)),Moon?(byte)36:dark?(byte)14:(byte)255,Moon?(byte)54:dark?(byte)26:(byte)255,Moon?(byte)107:dark?(byte)39:(byte)255));
        frost.Background=shadow;frost.Effect=new BlurEffect{Radius=blur,RenderingBias=RenderingBias.Performance};
    }
    readonly Border frost=new Border{Margin=new Thickness(-18)};
    void Palette(){
        dark=theme=="深色"||(theme=="系统"&&Convert.ToInt32(Registry.GetValue(@"HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize","AppsUseLightTheme",1)??1)==0);
        ink=Paint(dark?"#F4F7FF":"#152337");muted=Paint(dark?"#CBDAE8":"#44556A");
        card=Paint(dark?"#C427384A":"#DFFFFFFF");soft=Paint(dark?"#5733445A":"#1B506887");
        accent=follow?new SolidColorBrush(sample):Paint(custom);
        var c=((SolidColorBrush)accent).Color;
        highlight=dark?new SolidColorBrush(Color.FromRgb((byte)(133+c.R*.46),(byte)(133+c.G*.46),(byte)(133+c.B*.46))):accent;
    }
    void SaveLook(){
        if(demo)return;
        try{Directory.CreateDirectory(Path.GetDirectoryName(prefs));File.WriteAllLines(prefs,new[]{photo,dark.ToString(),material.ToString(),follow.ToString(),theme,custom,blur.ToString(),tint.ToString(),x.ToString(),y.ToString(),zoom.ToString(),developer.ToString()});Remember();}catch{Notify("无法保存外观偏好");}
    }
    // Import only the original appearance and referenced wallpaper copies once.
    internal static void ImportLook(string oldDir,string newDir){
        string target=Path.Combine(newDir,"appearance.txt"),source=Path.Combine(oldDir,"appearance.txt");
        if(File.Exists(target)||!File.Exists(source))return;
        try{
            var lines=File.ReadAllLines(source);if(lines.Length<3)return;
            Directory.CreateDirectory(newDir);
            string from=Path.Combine(oldDir,"Wallpapers"),to=Path.Combine(newDir,"Wallpapers");
            Func<string,string> copy=delegate(string path){
                if(String.IsNullOrEmpty(path)||!String.Equals(Path.GetDirectoryName(path),from,StringComparison.OrdinalIgnoreCase))return path;
                Guid id;
                if(!Guid.TryParseExact(Path.GetFileNameWithoutExtension(path),"N",out id)||Path.GetExtension(path)!=".png"||!File.Exists(path))return path;
                Directory.CreateDirectory(to);
                string dest=Path.Combine(to,Path.GetFileName(path));
                if(!File.Exists(dest))File.Copy(path,dest);
                return dest;
            };
            lines[0]=copy(lines[0]);
            string history=Path.Combine(oldDir,"wallpapers.json");
            if(File.Exists(history)){
                var items=(App.Json.Deserialize<Photo[]>(File.ReadAllText(history))??new Photo[0]).Where(a=>a!=null).Take(9).ToArray();
                foreach(var item in items)item.file=copy(item.file);
                File.WriteAllText(Path.Combine(newDir,"wallpapers.json"),App.Json.Serialize(items));
            }
            File.WriteAllLines(target,lines);
        }catch(IOException){}catch(UnauthorizedAccessException){}catch(ArgumentException){}catch(InvalidOperationException){}
    }
    void LoadLook(){
        if(!demo)ImportLook(Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Lunagi-WYU-RC"),Path.GetDirectoryName(prefs));
        if(!demo)ImportLook(Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"CampusLink"),Path.GetDirectoryName(prefs));
        if(!demo&&File.Exists(HistoryFile))try{recent.AddRange(App.Json.Deserialize<Photo[]>(File.ReadAllText(HistoryFile)));}catch{}
        if(!demo&&File.Exists(prefs))try{
            var a=File.ReadAllLines(prefs);developer=a.Length>11&&a[11]=="True";photo=a[0];theme=bool.Parse(a[1])?"深色":"浅色";material=int.Parse(a[2]);follow=a.Length<4||bool.Parse(a[3]);
            tint=material==3?.74:.82;
            if(a.Length>=10){theme=a[4];Paint(a[5]);custom=a[5];blur=Limit(a[6],0,50);tint=Limit(a[7],.56,1);x=Limit(a[8],0,1);y=Limit(a[9],0,1);if(a.Length>10)zoom=Limit(a[10],1,3);}
        }catch{}
        if(!demo&&!File.Exists(prefs)){Preset(1);return;}try{LoadPhoto(photo);}catch{LoadPhoto("lake.jpg");}Palette();
    }
    static double Limit(string v,double min,double max){return Math.Max(min,Math.Min(max,double.Parse(v)));}
    static readonly ControlTemplate buttonSkin=(ControlTemplate)XamlReader.Parse(@"<ControlTemplate xmlns='http://schemas.microsoft.com/winfx/2006/xaml/presentation' TargetType='Button'>
    <Border Name='Box' CornerRadius='{TemplateBinding Tag}' Background='{TemplateBinding Background}' BorderBrush='Transparent' BorderThickness='1' Padding='{TemplateBinding Padding}'>
    <Grid><ContentPresenter VerticalAlignment='Center' HorizontalAlignment='Stretch'/><Border Name='veil' Background='Transparent' CornerRadius='10' IsHitTestVisible='False'/></Grid></Border>
    <ControlTemplate.Triggers><Trigger Property='IsMouseOver' Value='True'><Setter TargetName='Box' Property='Opacity' Value='.82'/></Trigger>
    <Trigger Property='IsPressed' Value='True'><Setter TargetName='Box' Property='Opacity' Value='.62'/></Trigger>
    <Trigger Property='IsKeyboardFocused' Value='True'><Setter TargetName='Box' Property='BorderBrush' Value='#886885A0'/></Trigger>
    <Trigger Property='IsEnabled' Value='False'><Setter TargetName='Box' Property='Opacity' Value='.42'/></Trigger></ControlTemplate.Triggers></ControlTemplate>");
    TextBlock T(string text,double size=14,Brush color=null,bool bold=false,bool center=false){
        return new TextBlock{Text=text,FontSize=size,Foreground=color??ink,FontWeight=bold?FontWeights.SemiBold:FontWeights.Normal,TextWrapping=TextWrapping.Wrap,TextAlignment=center?TextAlignment.Center:TextAlignment.Left,VerticalAlignment=VerticalAlignment.Center};
    }
    TextBlock Glyph(string code,Brush brush,double size=18){
        var t=T(code,size,brush,false,true);t.FontFamily=new FontFamily("Segoe MDL2 Assets");return t;
    }
    Button B(object content,Action action,Brush bg=null,double height=45,double radius=13){
        var b=new Button{Template=buttonSkin,Tag=new CornerRadius(radius),Content=content,Background=bg??Brushes.Transparent,Height=height,Padding=new Thickness(0),Cursor=Cursors.Hand,FocusVisualStyle=null};
        b.Click+=delegate{try{action();}catch(Exception e){Notify(e.Message);}};return b;
    }
    void Add(FrameworkElement el,double top=8){el.Margin=Gap(top);body.Children.Add(el);}
    void Label(string text){Add(T(text,13,muted,true),11);}
    void Hint(string text){Add(T(text,12,muted),7);}
    void Notify(string text){
        message.Text=text;toast.Visibility=Visibility.Visible;hide.Stop();hide.Start();
    }
    void Header(string title,string parent=null){
        var g=new Grid{Height=38};g.Children.Add(T(title,21,ink,true,parent!=null));
        if(parent!=null){var b=B(Glyph("\uE72B",ink),()=>Go(parent),soft,34,17);b.Width=34;b.HorizontalAlignment=HorizontalAlignment.Left;AutomationProperties.SetName(b,"返回");g.Children.Add(b);}
        Add(g,0);
    }
    Button Primary(string text,Action action){
        var b=B(T(text,16,Brushes.White,true,true),action,accent,49,15);Add(b,15);return b;
    }
    Button Row(string title,string icon,Action action,string value="",bool? on=null){
        var g=new DockPanel{Margin=new Thickness(14,0,14,0)};
        var mark=Glyph(icon,highlight);mark.Width=22;mark.Margin=new Thickness(0,0,10,0);g.Children.Add(mark);
        FrameworkElement end;
        if(on.HasValue){
            var dot=new Border{Width=18,Height=18,CornerRadius=new CornerRadius(9),Background=Brushes.White,HorizontalAlignment=on.Value?HorizontalAlignment.Right:HorizontalAlignment.Left,Margin=new Thickness(3)};
            end=new Border{Width=41,Height=24,CornerRadius=new CornerRadius(12),Background=on.Value?accent:Paint("#8594A4"),Child=dot};
        }else end=Glyph("\uE76C",muted,12);
        DockPanel.SetDock(end,Dock.Right);g.Children.Add(end);
        if(value!=""){var v=T(value,12,muted);v.Margin=new Thickness(4,0,9,0);DockPanel.SetDock(v,Dock.Right);g.Children.Add(v);}
        g.Children.Add(T(title,14,ink,true));
        var b=B(g,action,card,page=="设置"?43:47);AutomationProperties.SetName(b,title+(on.HasValue?(on.Value?" 已开启":" 已关闭"):value));Add(b,6);return b;
    }
    void Choices(string[] labels,int chosen,Action<int> select){
        var group=new Uniform{Margin=new Thickness(3)};
        for(int i=0;i<labels.Length;i++){int j=i;var b=B(T(labels[i],13,i==chosen?Brushes.White:ink,true,true),()=>select(j),i==chosen?accent:Brushes.Transparent,34,10);group.Children.Add(b);}
        Add(new Border{Background=card,CornerRadius=new CornerRadius(13),Child=group});
    }
    void Field(string title,Control input){
        var g=new DockPanel{Margin=new Thickness(14,0,14,0)};var l=T(title,14,muted);l.Width=65;g.Children.Add(l);
        var old=input.Parent as Panel;if(old!=null)old.Children.Remove(input);
        input.BorderThickness=Gap(0);input.Background=Brushes.Transparent;input.Foreground=ink;input.FontSize=15;input.VerticalAlignment=VerticalAlignment.Center;
        if(input is TextBox)((TextBox)input).CaretBrush=ink;else ((PasswordBox)input).CaretBrush=ink;
        AutomationProperties.SetName(input,title);g.Children.Add(input);
        var border=new Border{CornerRadius=new CornerRadius(14),BorderThickness=new Thickness(1.5),Height=51,Background=card,Child=g};
        border.IsKeyboardFocusWithinChanged+=delegate{border.BorderBrush=border.IsKeyboardFocusWithin?highlight:Brushes.Transparent;};Add(border,12);
    }
    bool homeLogin,drawer,confirmForget;
    string diagnosticParent="设置";
    long due;
    Button powerButton;
    Border pulse;
    RotateTransform spinner;
    bool ForegroundVisible {get{return IsVisible&&WindowState!=WindowState.Minimized;}}
    void Spin(bool show){
        if(spinner!=null)spinner.BeginAnimation(RotateTransform.AngleProperty,show&&!demo&&SystemParameters.ClientAreaAnimation?
            new DoubleAnimation(0,360,TimeSpan.FromSeconds(1.7)){RepeatBehavior=RepeatBehavior.Forever}:null);
    }
    readonly Grid curtain=new Grid{Background=Paint("#75091829"),Visibility=Visibility.Collapsed};
    readonly StackPanel fields=new StackPanel();
    readonly TextBox editUser=new TextBox();
    readonly PasswordBox editPass=new PasswordBox();
    readonly Border drawerCard=new Border{CornerRadius=new CornerRadius(26,26,0,0),VerticalAlignment=VerticalAlignment.Bottom,Padding=new Thickness(26,14,26,30)};
    bool editRemember,editAuto,loginAuto,developer;
    static string Mask(string id){return id.Length==0?"添加账号":id.Length<7?"••••":id.Substring(0,3)+" •••• "+id.Substring(id.Length-3);}
    bool Active(){return snap.State=="online"||snap.Desired||snap.State=="external";}
    DockPanel titleBar;
    const string serviceParent="设置";
    void Go(string target,bool keep=false){
        if(!developer&&(target=="高级"||target=="网卡"||target=="诊断"))target="设置";
        if(target=="账号"){ShowAccount();return;}
        double pos=keep?scroll.VerticalOffset:0;
        Spin(false);spinner=null;page=target;body.Children.Clear();elapsed=null;powerButton=null;pulse=null;
        bool home=page=="连接";
        homeLogin=home&&!Active()&&(cfg.User==""||cfg.Password==""||snap.State=="rejected"||!cfg.Remember);
        int top=home?(homeLogin?(snap.State=="rejected"?147:204):snap.Desired&&snap.State!="online"?220:289):68;
        double previous=panel.Margin.Top;
        panel.Margin=new Thickness(18,top,18,18);Backdrop();
        switch(page){
            case "连接":if(homeLogin)Login();else Home();break;
            case "设置":SettingsPage();break;
            case "网络":Network();break;
            case "网卡":Adapters();break;
            case "高级":Advanced();break;
            case "外观":Looks();break;
            case "诊断":Diagnostics();break;
            case "服务":ServicePage();break;
            case "关于":About();break;
        }
        scroll.UpdateLayout();scroll.ScrollToVerticalOffset(pos);
        if(!demo&&ForegroundVisible&&SystemParameters.ClientAreaAnimation){
            if(top!=previous)panel.BeginAnimation(MarginProperty,new ThicknessAnimation(new Thickness(18,previous,18,18),panel.Margin,TimeSpan.FromMilliseconds(215)){EasingFunction=new QuadraticEase{EasingMode=EasingMode.EaseOut},FillBehavior=FillBehavior.Stop});
            if(!keep||top!=previous)body.BeginAnimation(OpacityProperty,new DoubleAnimation(.3,1,TimeSpan.FromMilliseconds(180)));
        }
    }
    void ToDiagnostics(){diagnosticParent=page;Go("诊断");}
    static string WaitingTitle(Snapshot s){return s.Message.StartsWith("等待网络恢复")?"等待网络恢复":"等待重试";}
    static string StatusText(Snapshot s,bool detailed){
        string msg=s.Message??"";
        if(detailed)return msg;
        switch(s.State){
            case "external":return "网络已通";
            case "connecting":return "正在连接校园网";
            case "finishing":return "正在结束上次连接，随后重连";
            case "checking":return "正在检查网络";
            case "rejected":return "登录未通过，请核对账号和密码";
            case "waiting":
                if(msg.Contains("无法确认是否需要登录"))return "暂时无法判断网络状态，稍后重试";
                if(msg.Contains("登录结果未知"))return "暂时无法确认登录结果";
                if(msg.Contains("配置已变化"))return "连接设置已变化，请检查网络设置";
                if(msg.Contains("等待网络恢复"))return "网络不可用，请检查网络连接";
                return "连接失败，请检查网络";
            case "idle":
                if(msg.Contains("注销未确认"))return "未能确认断开，请检查网络";
                if(!s.Desired&&(msg=="正在停止连接"||msg.StartsWith("已停止")||msg.Contains("注销")))return s.Running?"正在断开":"未连接";
                break;
        }
        return msg;
    }
    void Home(){
        bool online=snap.State=="online",pending=snap.Desired&&!online;
        string title=online?"已连接":snap.State=="finishing"?"等待重连":snap.State=="external"?"网络已通":snap.State=="checking"?"检查网络中":snap.State=="waiting"?WaitingTitle(snap):snap.State=="error"?"连接异常":pending?"正在连接":snap.Running&&snap.State=="idle"?"正在断开":"未连接";
        Add(T(title,24,online?highlight:ink,true,true),5);
        int size=pending?118:148;
        var ring=new Grid{Width=size,Height=size};
        pulse=new Border{CornerRadius=new CornerRadius(size/2),BorderThickness=new Thickness(2),BorderBrush=highlight,Opacity=0,RenderTransformOrigin=new Point(.5,.5)};ring.Children.Add(pulse);
        ring.Children.Add(new Border{Background=soft,CornerRadius=new CornerRadius(size/2)});
        powerButton=B(Glyph("\uE7E8",Brushes.White,pending?36:46),()=>Command(!snap.Desired),snap.Desired?accent:Paint("#627584"),size-24,(size-24)/2);
        if(Moon&&online){
            powerButton.Background=new LinearGradientBrush(Color.FromRgb(158,147,255),Color.FromRgb(92,70,232),90);
            powerButton.Effect=new DropShadowEffect{Color=Color.FromRgb(144,137,255),BlurRadius=24,Opacity=.85,ShadowDepth=0};
        }
        powerButton.Width=size-24;powerButton.ToolTip=online?"断开连接":snap.State=="external"?"停止自动连接":pending?"取消重试":"连接校园网";
        AutomationProperties.SetName(powerButton,(string)powerButton.ToolTip);ring.Children.Add(powerButton);
        if(pending&&snap.State!="external"){
            var arc=new System.Windows.Shapes.Path{Data=Geometry.Parse("M59 2 A57 57 0 0 1 116 59"),Stroke=highlight,StrokeThickness=3,RenderTransformOrigin=new Point(.5,.5),IsHitTestVisible=false};
            spinner=new RotateTransform();arc.RenderTransform=spinner;ring.Children.Add(arc);
            Spin(ForegroundVisible);
        }
        Add(ring,16);
        elapsed=T("",online?24:14,online?ink:muted,false,true);if(online)elapsed.FontFamily=new FontFamily("Consolas");Add(elapsed,13);RefreshTime();
        if(pending&&snap.State!="finishing"||developer&&snap.State=="error"){
            var group=new Uniform();
            if(pending)group.Children.Add(B(T("立即重试",14,highlight,true,true),Retry,card,38));
            if(developer)group.Children.Add(B(T("连接诊断",14,ink,false,true),ToDiagnostics,null,38));Add(group,7);
        }
        var line=new StackPanel{Orientation=Orientation.Horizontal,HorizontalAlignment=HorizontalAlignment.Center};
        line.Children.Add(Glyph("\uE77B",muted,15));var id=T("   "+Mask(cfg.User)+"    ",14,muted);line.Children.Add(id);line.Children.Add(Glyph("\uE76C",muted,11));
        var manage=B(line,ShowAccount,null,39);AutomationProperties.SetName(manage,"管理账号");Add(manage,pending?6:14);
    }
    void Ripple(){
        if(pulse==null||!ForegroundVisible||!SystemParameters.ClientAreaAnimation)return;
        var s=new ScaleTransform();pulse.RenderTransform=s;
        var t=TimeSpan.FromMilliseconds(900);
        s.BeginAnimation(ScaleTransform.ScaleXProperty,new DoubleAnimation(.9,1.26,t));
        s.BeginAnimation(ScaleTransform.ScaleYProperty,new DoubleAnimation(.9,1.26,t));
        pulse.BeginAnimation(OpacityProperty,new DoubleAnimation(.58,0,t));
    }
    async void Retry(){
        if(demo||busy)return;
        busy=true;
        try{await Task.Run(()=>ControlClient.Send("check"));due=0;Notify("已请求立即检查");}catch{Notify("后台暂时无法响应");}finally{busy=false;}
    }
    void RefreshTime(){
        if(elapsed==null)return;
        var time=TimeSpan.FromTicks(Math.Max(0,DateTime.UtcNow.Ticks-snap.Since));
        int left=(int)Math.Ceiling((due-DateTime.UtcNow.Ticks)/(double)TimeSpan.TicksPerSecond);
        if(snap.State=="online")elapsed.Text=snap.Since==0?"认证正常":String.Format("{0:00}:{1:00}:{2:00}",(int)time.TotalHours,time.Minutes,time.Seconds);
        else if(snap.State=="external")elapsed.Text=developer?"本机尚未认证，正在等待认证入口":"需要登录时将自动连接";
        else if(due>0)elapsed.Text=StatusText(snap,developer).Split('·')[0].Trim()+"\n"+(left>0?left+" 秒后自动重试":"正在重新检查…");
        else if(snap.State=="idle"&&!snap.Desired&&snap.Message=="尚未连接")elapsed.Text="点击上方开关连接";
        else elapsed.Text=StatusText(snap,developer);
        if(!developer&&snap.State=="idle"&&(elapsed.Text=="未连接"||elapsed.Text=="正在断开"))elapsed.Text="";
    }
    FrameworkElement Input(string title,Control input){
        var g=new DockPanel{Margin=new Thickness(14,0,14,0)};var l=T(title,14,muted);l.Width=65;g.Children.Add(l);
        var old=input.Parent as Panel;if(old!=null)old.Children.Remove(input);
        input.BorderThickness=Gap(0);input.Background=Brushes.Transparent;input.Foreground=ink;input.FontSize=15;input.VerticalAlignment=VerticalAlignment.Center;
        if(input is TextBox)((TextBox)input).CaretBrush=ink;
        else{
            var pw=(PasswordBox)input;pw.CaretBrush=ink;
            var eye=B(Glyph("\uE890",muted),()=>{},null,37);eye.Width=39;eye.ToolTip="按住查看密码";AutomationProperties.SetName(eye,"按住查看密码");
            DockPanel.SetDock(eye,Dock.Right);g.Children.Add(eye);
            var text=T("",14,ink);text.Visibility=Visibility.Collapsed;text.TextWrapping=TextWrapping.NoWrap;text.TextTrimming=TextTrimming.CharacterEllipsis;
            Action conceal=()=>{text.Text="";text.Visibility=Visibility.Collapsed;pw.Visibility=Visibility.Visible;};
            eye.PreviewMouseLeftButtonDown+=(o,e)=>{eye.CaptureMouse();text.Text=pw.Password;pw.Visibility=Visibility.Collapsed;text.Visibility=Visibility.Visible;e.Handled=true;};
            eye.PreviewMouseLeftButtonUp+=(o,e)=>{eye.ReleaseMouseCapture();conceal();e.Handled=true;};
            eye.LostMouseCapture+=delegate{conceal();};eye.MouseLeave+=delegate{conceal();};
            g.Children.Add(text);
        }
        input.Visibility=Visibility.Visible;AutomationProperties.SetName(input,title);g.Children.Add(input);
        var border=new Border{CornerRadius=new CornerRadius(14),BorderThickness=new Thickness(1.5),Height=51,Background=card,Child=g};
        border.IsKeyboardFocusWithinChanged+=delegate{border.BorderBrush=border.IsKeyboardFocusWithin?highlight:Brushes.Transparent;};return border;
    }
    async Task<bool> SaveUser(Settings s){
        if(busy||demo)return false;
        busy=true;
        try{
            await Task.Run(()=>Store.Save(s));return true;
        }catch(InvalidOperationException ex){Notify(ex.Message);return false;}
         catch{Notify("无法保存设置，请检查后台或关闭旧版服务");return false;}
        finally{busy=false;}
    }
    // A first install is a separate, explicitly confirmed operation. Never
    // record automatic startup in a portable profile, including on UAC denial.
    static bool AccountOptions(Settings s,bool save,bool automatic,bool hasService){
        s.Remember=save;
        s.Automatic=save&&automatic&&hasService;
        return save&&automatic&&!hasService;
    }
    async void ApplyAccount(string name,string password,bool save,bool automatic,bool connect){
        if(busy||demo)return;
        var s=Clone(cfg);s.User=name;s.Password=password;
        bool request=AccountOptions(s,save,automatic,installed);
        s.OwnerSid=System.Security.Principal.WindowsIdentity.GetCurrent().User.Value;
        if(!await SaveUser(s))return;
        cfg=s;user.Text=s.User;pass.Password=s.Password;remember=s.Remember;loginAuto=s.Automatic;
        if(drawer)CloseDrawer();
        if(request&&snap.State!="rejected"){InstallPrompt(connect);return;}
        if(connect)Command(true);else Go(page);
        if(request)Notify("请先手动连接成功，再到设置开启开机自动连接");
        else if(!connect)Notify(name==""?"已忘记账号":"已保存，下次连接生效");
    }
    void Login(){
        Add(T("登录校园网",21,ink,true,true),7);
        if(snap.State=="rejected")Hint("登录未通过，请核对账号、密码或网络设置。");
        else if(snap.State=="error")Hint(StatusText(snap,developer));
        Add(Input("账号",user),17);Add(Input("密码",pass),12);
        Row("记住账号密码","\uE72E",()=>{remember=!remember;if(!remember)loginAuto=false;Go("连接",true);},"",remember);
        Row("开机自动连接","\uE7E8",()=>{if(!remember){Notify("请先开启记住账号密码");return;}loginAuto=!loginAuto;Go("连接",true);},"",loginAuto);
        Primary("连接校园网",()=>{
            if(busy||demo)return;
            if(user.Text.Trim()==""||pass.Password==""){Notify("请输入账号和密码");return;}
            ApplyAccount(user.Text.Trim(),pass.Password,remember,loginAuto,true);
        }).IsDefault=true;
        if(developer&&snap.State=="rejected")Add(B(T("连接诊断",14,highlight,false,true),ToDiagnostics,null,32));
    }
    void CloseDrawer(){
        drawer=false;curtain.Visibility=Visibility.Collapsed;editPass.Clear();fields.Children.Clear();panel.IsEnabled=true;
    }
    void ShowAccount(){
        editUser.Text=cfg.User;editPass.Password=cfg.Password;editRemember=cfg.Remember;editAuto=editRemember&&installed&&cfg.Automatic;
        drawer=true;panel.IsEnabled=false;curtain.Visibility=Visibility.Visible;confirmForget=false;
        DrawAccount();
        var offset=new TranslateTransform();drawerCard.RenderTransform=offset;
        if(!demo&&SystemParameters.ClientAreaAnimation)offset.BeginAnimation(TranslateTransform.YProperty,new DoubleAnimation(285,0,TimeSpan.FromMilliseconds(235)){EasingFunction=new CubicEase{EasingMode=EasingMode.EaseOut}});
    }
    void DrawAccount(){
        fields.Children.Clear();drawerCard.Background=dark?Paint("#142133"):Paint("#F2F5FA");
        fields.Children.Add(new Border{Height=4,Width=42,CornerRadius=new CornerRadius(2),Background=soft});
        var header=new DockPanel{Margin=Gap(12)};var close=B(Glyph("\uE711",ink,14),CloseDrawer,soft,32,16);close.Width=32;DockPanel.SetDock(close,Dock.Right);header.Children.Add(close);header.Children.Add(T("账号管理",20,ink,true));fields.Children.Add(header);
        if(confirmForget){
            fields.Children.Add(T("清除保存的账号和密码，同时关闭开机自动连接。当前连接不会中断。",14,ink));
            var yes=B(T("确认忘记账号",15,Brushes.White,true,true),()=>Commit(true),Paint("#AB365D"));yes.Margin=Gap(18);fields.Children.Add(yes);
            fields.Children.Add(B(T("取消",14,ink,false,true),()=>{confirmForget=false;DrawAccount();}));return;
        }
        var a=Input("账号",editUser);a.Margin=Gap(18);fields.Children.Add(a);
        var b=Input("密码",editPass);b.Margin=Gap(10);fields.Children.Add(b);
        var toggle=B(T(editRemember?"✓   记住账号密码":"○   记住账号密码",14,highlight,true),()=>{editRemember=!editRemember;if(!editRemember)editAuto=false;DrawAccount();});fields.Children.Add(toggle);
        fields.Children.Add(B(T(editAuto?"✓   开机自动连接":"○   开机自动连接",14,highlight,true),()=>{if(!editRemember){Notify("请先开启记住账号密码");return;}editAuto=!editAuto;DrawAccount();}));
        fields.Children.Add(T("修改下次连接生效。取消记忆会关闭开机自连。",12,muted));
        var save=B(T("保存修改",15,Brushes.White,true,true),()=>Commit(false),accent,48);save.Margin=Gap(17);fields.Children.Add(save);
        fields.Children.Add(B(T("忘记此账号",14,dark?Brushes.LightSalmon:Brushes.Firebrick,false,true),()=>{confirmForget=true;DrawAccount();}));
    }
    void Commit(bool forget){
        if(demo||busy)return;
        if(!forget&&(editUser.Text.Trim()==""||editPass.Password=="")){Notify("请输入账号和密码");return;}
        ApplyAccount(forget?"":editUser.Text.Trim(),forget?"":editPass.Password,!forget&&editRemember,editAuto,false);
    }
    readonly Grid guide=new Grid{IsHitTestVisible=false};
    readonly Grid editing=new Grid();

    string HistoryFile{get{return Path.Combine(Path.GetDirectoryName(prefs),"wallpapers.json");}}
    public sealed class Photo {
        public string file,color;public double left,top,scale,alpha,radius;public int style;public bool auto;
    }
    Photo Backup(){
        return new Photo{file=photo,color=custom,left=x,top=y,scale=zoom,alpha=tint,radius=blur,style=material,auto=follow};
    }
    Photo before;
    readonly System.Collections.Generic.List<Photo> recent=new System.Collections.Generic.List<Photo>();
    void Remember(){
        if(demo)return;
        try{
            var item=Backup();recent.RemoveAll(a=>a.file==photo);recent.Insert(0,item);
            while(recent.Count>9)recent.RemoveAt(recent.Count-1);
            File.WriteAllText(HistoryFile,App.Json.Serialize(recent));
        }catch{}
    }
    void UsePhoto(Photo p){
        LoadPhoto(p.file);x=p.left;y=p.top;zoom=p.scale;custom=p.color;follow=p.auto;tint=p.alpha;blur=p.radius;material=p.style;
    }
    void Pick(string name){
        try{
            var prior=recent.FirstOrDefault(a=>a.file==name);
            if(prior==null){LoadPhoto(name);x=y=.5;zoom=1;}else UsePhoto(prior);
            Look();
        }catch{Notify("此照片已不可用");}
    }
    void EditPhoto(string path){
        if(drawer||editing.Visibility==Visibility.Visible)return;
        before=Backup();
        try{if(path!=photo){LoadPhoto(path);x=y=.5;zoom=1;Backdrop();}}
        catch{Notify("请选择本地 JPG 或 PNG 图片");return;}
        titleBar.Visibility=Visibility.Collapsed;panel.Visibility=Visibility.Collapsed;editing.Visibility=Visibility.Visible;
        guide.Visibility=Visibility.Visible;guide.Opacity=.45;
    }
    void FinishPhoto(bool save){
        try{
            if(!save)UsePhoto(before);
            else if(!demo&&Path.IsPathRooted(photo)){
                string dir=Path.Combine(Path.GetDirectoryName(prefs),"Wallpapers");
                Directory.CreateDirectory(dir);
                string target=Path.Combine(dir,Guid.NewGuid().ToString("N")+".png");
                if(!String.Equals(Path.GetDirectoryName(photo),dir,StringComparison.OrdinalIgnoreCase)){
                    var encoder=new PngBitmapEncoder();encoder.Frames.Add(BitmapFrame.Create(image));
                    using(var f=File.Create(target))encoder.Save(f);
                    photo=target;
                }
            }
        }catch{if(save){Notify("壁纸无法保存，请检查本机空间");return;}LoadPhoto("lake.jpg");}
        titleBar.Visibility=Visibility.Visible;editing.Visibility=Visibility.Collapsed;panel.Visibility=Visibility.Visible;
        if(save)Look();else{Palette();Go(page,true);}
    }
    void Editor(){
        editing.Visibility=Visibility.Collapsed;frame.Children.Add(editing);editing.Children.Add(guide);
        guide.Children.Add(new Border{CornerRadius=new CornerRadius(26),Background=Brushes.White,BorderBrush=Brushes.White,BorderThickness=new Thickness(2),Margin=new Thickness(18,289,18,18)});
        var top=new Uniform{VerticalAlignment=VerticalAlignment.Top,Margin=new Thickness(12,8,12,0),Height=48,Background=Paint("#DE16283A")};
        top.Children.Add(B(T("取消",15,Brushes.White,false,true),()=>FinishPhoto(false)));
        top.Children.Add(T("调整壁纸",15,Brushes.White,true,true));
        top.Children.Add(B(T("完成",15,Brushes.White,true,true),()=>FinishPhoto(true)));editing.Children.Add(top);
        var controls=new StackPanel{VerticalAlignment=VerticalAlignment.Bottom,Margin=new Thickness(18,0,18,20),Background=Paint("#DD16283A")};
        var hint=T("拖动照片移动，滚轮缩放。浅色区域为连接面板。",13,Brushes.White,false,true);hint.Margin=Gap(10);controls.Children.Add(hint);
        var buttons=new Uniform();controls.Children.Add(buttons);
        buttons.Children.Add(B(T("重置",14,Brushes.White,false,true),()=>{x=y=.5;zoom=1;Crop();}));
        buttons.Children.Add(B(T("−",22,Brushes.White,false,true),()=>Zoom(-.1)));
        buttons.Children.Add(B(T("＋",20,Brushes.White,false,true),()=>Zoom(.1)));
        buttons.Children.Add(B(T("面板预览",14,Brushes.White,false,true),()=>guide.Visibility=guide.IsVisible?Visibility.Collapsed:Visibility.Visible));
        editing.Children.Add(controls);
        PreviewMouseWheel+=(s,e)=>{if(editing.IsVisible){Zoom(e.Delta/1200.0);e.Handled=true;}};
        AllowDrop=true;
        DragOver+=(s,e)=>{e.Effects=e.Data.GetDataPresent(DataFormats.FileDrop)?DragDropEffects.Copy:DragDropEffects.None;e.Handled=true;};
        Drop+=(s,e)=>{var paths=e.Data.GetData(DataFormats.FileDrop) as string[];if(paths!=null&&paths.Length==1)EditPhoto(paths[0]);};
    }
    void Zoom(double amount){zoom=Math.Max(1,Math.Min(3,zoom+amount));Crop();}
    readonly System.Windows.Controls.Primitives.Popup quick=new System.Windows.Controls.Primitives.Popup{AllowsTransparency=true,StaysOpen=false,Placement=System.Windows.Controls.Primitives.PlacementMode.MousePoint};
    void Quick(){
        if(quick.IsOpen){quick.IsOpen=false;return;}
        var p=new StackPanel{Width=248};
        Action show=()=>{quick.IsOpen=false;Open();};
        var line=new DockPanel();var settings=B(Glyph("\uE713",ink),()=>{show();Go("设置");},soft,34,17);settings.Width=34;
        DockPanel.SetDock(settings,Dock.Right);line.Children.Add(settings);line.Children.Add(T("Lunagi",18,ink,true));p.Children.Add(line);
        var st=T(snap.State=="online"?"已连接":StatusText(snap,developer),15,highlight,true);st.Margin=Gap(12);p.Children.Add(st);
        var info=T(Mask(cfg.User),13,muted);info.Margin=Gap(6);p.Children.Add(info);
        var pair=new Uniform{Margin=Gap(14)};pair.Children.Add(B(T("打开主页",14,ink,true,true),()=>{show();Go("连接");},soft));
        pair.Children.Add(B(T(snap.Desired?"断开":"连接",14,Brushes.White,true,true),()=>{quick.IsOpen=false;if(!snap.Desired&&cfg.Password==""){Open();Go("连接");}else Command(!snap.Desired);},accent));p.Children.Add(pair);
        p.Children.Add(B(T("退出界面",13,muted,false,true),()=>{quick.IsOpen=false;quit=true;Close();}));
        quick.Child=new Border{Padding=new Thickness(16,14,16,4),CornerRadius=new CornerRadius(18),Background=dark?Paint("#142033"):Brushes.White,BorderBrush=soft,BorderThickness=new Thickness(1),Child=p};
        quick.IsOpen=true;
    }
    static Settings Clone(Settings s){return App.Json.Deserialize<Settings>(App.Json.Serialize(s));}

    bool router;
    string adapter,entry;
    void Edit(Settings s){
        adapter=s.Network;entry=new Uri(s.Portal).GetLeftPart(UriPartial.Path);router=s.Router;
    }
    async void ToggleAuto(){
        if(busy||demo)return;
        if(!cfg.Remember||cfg.Password==""||cfg.User==""){ShowAccount();Notify("请先填写账号并记住密码");return;}
        if(!installed){
            if(snap.State=="rejected"){Notify("请先核对账号并连接成功");return;}
            InstallPrompt(false);return;
        }
        if(snap.Version!=App.Release){Go("服务");Notify("请先检查后台版本");return;}
        var s=Clone(cfg);s.Automatic=!cfg.Automatic;
        if(!await SaveUser(s))return;
        cfg=s;loginAuto=s.Automatic;
        if(page=="设置")Go(page,true);
        Notify(s.Automatic?"下次开机将自动连接":"已关闭开机自动连接");
    }
    void SettingsPage(){
        Header("设置","连接");
        Row("开机自动连接","\uE7E8",ToggleAuto,"",installed&&cfg.Automatic);
        Row("账号管理","\uE77B",ShowAccount,Mask(cfg.User));
        Row("网络连接","\uE701",()=>{Edit(cfg);Go("网络");},cfg.Router?"路由器":"电脑直连");
        Row("背景与外观","\uEB9F",()=>Go("外观"),theme);
        Label("更多");
        if(installed||developer)Row(developer?"后台服务":"管理开机后台","\uE713",()=>Go("服务"),!installed?"未安装":snap.Version==App.Release?"已安装":snap.Version==""?"检查状态":"可更新");
        Row("开发者模式","\uE943",()=>{developer=!developer;SaveLook();Go("设置",true);},"",developer);
        if(developer)Row("连接诊断","\uE9D9",ToDiagnostics);
        Row("关于 Lunagi","\uE946",()=>Go("关于"),"Single 14 Diag 1");
    }
    void Network(){
        Header("网络连接","设置");
        Row("通过路由器连接校园网","\uE701",()=>{if(developer||demo){router=!router;Go("网络",true);}else SaveNet(!cfg.Router);},"",router);
        Hint(router?"优先使用校园网提供的地址，缺少时再向路由器查询。":"电脑直接连接校园网时，保持关闭即可。");
        if(developer)Row("高级设置","\uE713",()=>Go("高级"),adapter==""?"自动网卡":adapter);
        if(developer)Primary("保存网络设置",()=>SaveNet(router));else Hint("更改自动保存，下次连接生效。");
    }
    void SaveNet(bool useRouter){
        var s=Clone(cfg);
        Uri portal;
        if(!Uri.TryCreate(entry,UriKind.Absolute,out portal)||!App.ValidPortal(portal)){Notify(developer?"请填写已核实的五邑 HTTP 7001 门户地址":"连接设置无效，请检查网络设置");return;}
        if(installed&&snap.Version!=App.Release){Notify("请先在设置中更新后台，再保存网络设置");return;}
        s.Portal=portal.GetLeftPart(UriPartial.Path);s.Router=useRouter;s.Network=adapter;
        Action save=async ()=>{if(!await SaveUser(s))return;cfg=s;Edit(s);if(page=="高级")Go("设置");else if(page=="网络")Go(page,true);Notify("已保存，下次连接生效");};
        if(new Uri(cfg.Portal).GetLeftPart(UriPartial.Authority)!=portal.GetLeftPart(UriPartial.Authority)){
            Confirm("认证服务器将改为 "+portal.GetLeftPart(UriPartial.Authority)+"。HTTP 无法验证其身份，后续自动认证会向该地址发送凭据。请核实后再保存。",save);return;}
        save();
    }
    void Adapters(){
        Header("校园网网卡","高级");
        Row("自动选择","\uE701",()=>{adapter="";Go("高级");},adapter==""?"已选":"");
        foreach(var item in Adapter.List()){
            var a=item;Row(a.Name,"\uE839",()=>{adapter=a.Name;Go("高级");},a.Name==adapter?"已选":a.IP);
        }
    }
    void Advanced(){
        Header("高级设置","网络");
        Row("校园网网卡","\uE839",()=>Go("网卡"),adapter==""?"自动选择":adapter);
        Label("认证入口");var box=new TextBox{Text=entry};box.TextChanged+=delegate{entry=box.Text;};Field("地址",box);
        Hint("仅保存认证入口，不保存地址参数。每次连接重新获取当前地址。");
        Row("检测路由器 WAN 地址","\uE721",async ()=>{
            string selected=adapter;
            Notify("正在读取路由器…");var ip=await Task.Run(()=>Router.Read(selected));Notify(ip==""?"未读取到 WAN 地址，直连可忽略":"WAN IPv4   "+ip);
        });
        Row("载入上次成功的配置","\uE777",()=>{try{Edit(Journal.Restore(installed));Go("网络");Notify("已载入，保存后生效");}catch{Notify("暂无可用记录");}});
        Primary("保存网络设置",()=>SaveNet(router));
    }
    bool session;
    void Diagnostics(){
        Header("连接诊断",diagnosticParent);
        Label("当前连接");
        var beat=snap.Heartbeat==0?"暂无记录":new DateTime(snap.Heartbeat,DateTimeKind.Utc).ToLocalTime().ToString("HH:mm:ss");
        Add(T((snap.Network==""?"未选择网卡":snap.Network)+"   ·   最近心跳 "+beat+"\n今日中断 "+snap.Drops+" 次     自动恢复 "+snap.Recoveries+" 次"));
        var summary=T(note,13,muted);
        Primary("检测网络",async ()=>{
            summary.Text="正在检查联网、DNS 和本机组件…";
            try{var selected=snap.Network==""?cfg.Network:snap.Network;note=await Task.Run(()=>Inspect(selected));summary.Text=note;}catch{summary.Text="检测未完成";}
        });
        Add(summary);
        Choices(new[]{"最近 14 天","本次运行"},session?1:0,i=>{session=i==1;Go("诊断",true);});
        string report=demo?"09:25:32   认证在线\n09:25:30   正在连接":Journal.Report(installed);
        string lines=session?String.Join("\n",snap.Logs.Reverse()):report;
        var log=new TextBox{Text=lines,IsReadOnly=true,Height=119,TextWrapping=TextWrapping.Wrap,VerticalScrollBarVisibility=ScrollBarVisibility.Auto,Background=card,Foreground=ink,BorderThickness=Gap(0),Padding=new Thickness(10),FontSize=12};
        Add(log);
        Row("导出脱敏历史记录","\uE896",()=>{var f=new SaveFileDialog{FileName="Lunagi-"+DateTime.Now.ToString("yyyyMMdd")+".txt",Filter="文本文件|*.txt"};if(f.ShowDialog(this)==true)File.WriteAllText(f.FileName,demo?report:Journal.Report(installed),new System.Text.UTF8Encoding(false));});
    }
    void Look(){Palette();SaveLook();Go(page,true);}
    static readonly ControlTemplate track=(ControlTemplate)XamlReader.Parse(@"<ControlTemplate xmlns='http://schemas.microsoft.com/winfx/2006/xaml/presentation' TargetType='Slider'>
<Grid Height='25' Background='Transparent'><Border Height='5' CornerRadius='2.5' Background='{TemplateBinding Background}'/>
<Track Name='PART_Track' VerticalAlignment='Center'>
<Track.DecreaseRepeatButton><RepeatButton Command='Slider.DecreaseLarge'><RepeatButton.Template><ControlTemplate TargetType='RepeatButton'><Border CornerRadius='2.5' Height='5' Background='{Binding Foreground, RelativeSource={RelativeSource AncestorType=Slider}}'/></ControlTemplate></RepeatButton.Template></RepeatButton></Track.DecreaseRepeatButton>
<Track.Thumb><Thumb Width='19' Height='19'><Thumb.Template><ControlTemplate TargetType='Thumb'><Border Background='White' CornerRadius='10' BorderThickness='3' BorderBrush='{Binding Foreground, RelativeSource={RelativeSource AncestorType=Slider}}'/></ControlTemplate></Thumb.Template></Thumb></Track.Thumb>
<Track.IncreaseRepeatButton><RepeatButton Opacity='0' Command='Slider.IncreaseLarge'/></Track.IncreaseRepeatButton>
</Track></Grid></ControlTemplate>");
    void SliderRow(string label,double value,double min,double max,Action<double> set){
        var g=new DockPanel{Height=28};var t=T(label,13);t.Width=86;g.Children.Add(t);
        var s=new Slider{Template=track,Background=soft,Minimum=min,Maximum=max,Value=value,IsMoveToPointEnabled=true,VerticalAlignment=VerticalAlignment.Center,Foreground=highlight};
        AutomationProperties.SetName(s,label);s.ValueChanged+=delegate{set(s.Value);Backdrop();};s.LostMouseCapture+=delegate{SaveLook();};s.KeyUp+=delegate{SaveLook();};g.Children.Add(s);Add(g,1);
    }
    static int ClearCopies(string dir,string current){
        if(!Directory.Exists(dir))return 0;
        if((File.GetAttributes(dir)&FileAttributes.ReparsePoint)!=0)throw new IOException();
        int count=0;
        foreach(string file in Directory.GetFiles(dir,"*.png")){
            Guid id;
            if(!Guid.TryParseExact(Path.GetFileNameWithoutExtension(file),"N",out id)||
                string.Equals(file,current,StringComparison.OrdinalIgnoreCase)||
                (File.GetAttributes(file)&FileAttributes.ReparsePoint)!=0)continue;
            File.Delete(file);count++;
        }
        return count;
    }
    void Looks(){
        Header("背景与外观","设置");
        Choices(new[]{"晨汐","月澜","暮樱"},photo=="lake.jpg"&&!follow?Array.IndexOf(new[]{"#00816F","#6653DC","#CA2964"},custom):-1,i=>{Preset(i);SaveLook();Go(page,true);});
        var pics=new Uniform();
        foreach(string item in new[]{"lake.jpg","forest.jpg","beach.jpg"}){
            string name=item;var thumb=new Border{CornerRadius=new CornerRadius(12),Background=new ImageBrush(ReadPhoto(name)){Stretch=Stretch.UniformToFill},BorderThickness=new Thickness(3),BorderBrush=name==photo?highlight:Brushes.Transparent,Height=66};
            var b=B(thumb,()=>{Pick(name);},null,70);b.Margin=new Thickness(2,0,2,0);b.ToolTip=name=="lake.jpg"?"山湖":name=="forest.jpg"?"雾林":"海岸";pics.Children.Add(b);
        }
        Add(pics);
        Row("选择本地照片","\uE8B7",()=>{var f=new OpenFileDialog{Filter="图片|*.jpg;*.jpeg;*.png"};if(f.ShowDialog(this)==true){try{EditPhoto(f.FileName);}catch{Notify("图片无法读取，请使用本地 JPG 或 PNG");}}});
        Row("调整构图","\uE7A7",()=>EditPhoto(photo),"拖动与缩放");
        var history=new Uniform();
        foreach(var item in recent.Where(a=>Path.IsPathRooted(a.file)&&File.Exists(a.file)).Take(6)){
            var file=item.file;
            try{var pic=ReadPhoto(file);var tile=new Border{Height=42,CornerRadius=new CornerRadius(9),Background=new ImageBrush(pic){Stretch=Stretch.UniformToFill}};var b=B(tile,()=>Pick(file),null,44);b.Margin=new Thickness(2);history.Children.Add(b);}catch{}
        }
        if(history.Children.Count>0){history.Columns=6;Add(history);}
        Choices(new[]{"浅色","深色","跟随系统"},theme=="系统"?2:theme=="深色"?1:0,i=>{theme=new[]{"浅色","深色","系统"}[i];Look();});
        var colors=new Uniform();
        foreach(string value in new[]{"自动","#007470","#235FC0","#7849BA","#AB365D","#A14417"}){
            string c=value;bool auto=c=="自动",sel=auto?follow:!follow&&custom==c;
            var b=B(T(auto?"自动":sel?"✓":"",13,auto&&!sel?ink:Brushes.White,true,true),()=>{follow=auto;if(!auto)custom=c;Look();},auto?(sel?accent:card):Paint(c),32,16);
            b.Margin=new Thickness(3,0,3,0);AutomationProperties.SetName(b,c);colors.Children.Add(b);
        }
        Add(colors,12);
        Choices(new[]{"云母","亚克力","纯色"},material==2?0:material==3?1:2,i=>{material=new[]{2,3,1}[i];tint=i==1?.72:.82;Look();});
        if(material!=1)SliderRow("背景模糊",blur,0,50,v=>blur=v);
        if(material!=1)SliderRow("面板透明度",1-tint,0,.44,v=>tint=1-v);else Hint("切换到云母或亚克力可调节透明度。");

        Hint("拖入本地图片并保存后，会在本机保留副本。");
        if(recent.Any(a=>Path.IsPathRooted(a.file))||Directory.Exists(Path.Combine(Path.GetDirectoryName(prefs),"Wallpapers")))
            Row("清理壁纸历史与旧缓存","\uE74D",()=>Confirm("清空最近使用记录并删除旧壁纸缓存，保留当前壁纸和外部原图。此操作无法撤销。",()=>{
                if(demo)return;
                try{
                    int count=ClearCopies(Path.Combine(Path.GetDirectoryName(prefs),"Wallpapers"),photo);
                    File.Delete(HistoryFile);recent.Clear();Go("外观");Notify("已清空历史，删除 "+count+" 张缓存图片");
                }catch{Notify("部分缓存未清理，请检查文件权限");}
            }));
    }
    void InstallPrompt(bool connect){
        // Show the prompt on a settings page so connection updates cannot dismiss it.
        Go("设置");
        Confirm("将请求管理员权限，安装开机后台并保存加密凭据。后台可在登录 Windows 前认证，安装成功后会重新连接。采用 HTTP，无法核实服务器身份。请先关闭旧版自动认证。可在设置中移除，期间可能断网。",InstallAuto);
        if(connect)Row("仅本次连接，不安装后台","\uE701",()=>{Go("连接");Command(true);});
    }
    async void InstallAuto(){
        if(busy||installed||!cfg.Remember||cfg.Password==""||cfg.User==""||snap.State=="rejected")return;
        busy=true;
        try{
            var s=Clone(cfg);s.Automatic=true;
            App.EnsureOldStopped(true);
            Notify("正在切换到开机后台");
            if(!await Task.Run(()=>App.InstallFromUI(s))){
                installed=App.Installed;
                Notify(installed?"安装未完成，请检查后台服务":"开机后台未启用，可手动连接");return;
            }
            installed=App.Installed;
            if(!installed){Notify("未找到后台服务");return;}
            cfg=s;loginAuto=true;
            try{Update(await Task.Run(()=>ControlClient.Send("connect")));}
            catch{Notify("后台已安装，请点击连接确认接管");return;}
            Go("连接");
        }catch(InvalidOperationException ex){Notify(ex.Message);}catch{Notify("自动连接设置未保存");}finally{busy=false;}
    }
    void Confirm(string text,Action ok){
        scroll.ScrollToTop();body.Children.Clear();Header("确认操作",page);Add(T(text),22);
        Primary("继续",()=>{Go(page);ok();});Row("取消","\uE711",()=>Go(page));
    }
    async void Admin(string arg){
        if(busy)return;busy=true;
        try{
            using(var p=Process.Start(new ProcessStartInfo(Assembly.GetExecutingAssembly().Location,arg){UseShellExecute=true,Verb="runas"})){
                await Task.Run(()=>p.WaitForExit());if(p.ExitCode!=0){Notify("操作未完成");return;}
            }
            installed=App.Installed;
            if(!installed){cfg=Store.Read(false);snap=new Snapshot();user.Text="";pass.Clear();remember=loginAuto=false;}
            else Update(await Task.Run(()=>ControlClient.Send("status")));
            Go("设置");Notify("后台设置已更新");
        }catch{Notify("已取消或操作未完成");}finally{busy=false;}
    }
    void ServicePage(){
        Header(developer?"后台服务":"管理开机后台",serviceParent);Label(installed?"开机后台已安装":"本地连接");
        Hint(installed?"关闭窗口不影响后台。"+(developer?"当前后台接口 "+snap.Version:""):"从托盘退出程序将停止连接。");
        Hint("开机自动连接可在设置首页开启或关闭。");
        if(installed){
            if(File.Exists(Path.Combine(App.Bin,"update.pending")))Row("恢复上次更新","\uE895",()=>Confirm("将恢复备份并重新启动后台。",()=>Admin("--update")));
            else if(snap.Version!=App.Release)Row("更新后台","\uE895",()=>Confirm("更新会备份旧程序并短暂断网。",()=>Admin("--update")));
            if(File.Exists(Path.Combine(App.Bin,"previous.sha256"))&&!File.Exists(Path.Combine(App.Bin,"update.pending")))Row("回退上次更新","\uE895",()=>Confirm("将使用校验通过的上次后台，期间可能断网。",()=>Admin("--rollback")));
            Row("移除开机后台","\uE74D",()=>Confirm("将停止当前连接并删除此候选的后台、账号和连接记录。旧版保持不变。",()=>Admin("--remove-auto")));
        }
    }
    internal static bool Welcome(){
        string dir=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Lunagi-Single");
        string flag=Path.Combine(dir,"notice-v1.seen");
        if(File.Exists(flag))return true;
        if(Notice(null).ShowDialog()!=true)return false;
        try{Directory.CreateDirectory(dir);File.WriteAllText(flag,"1");}catch(IOException){}catch(UnauthorizedAccessException){}
        return true;
    }
    static Window Notice(Window owner){
        var w=new Window{Title="Lunagi · 使用与隐私",Width=412,SizeToContent=SizeToContent.Height,
            MaxHeight=SystemParameters.WorkArea.Height,ResizeMode=ResizeMode.NoResize,Icon=ReadPhoto("Mark.png"),
            Background=Brushes.White,FontFamily=new FontFamily("Microsoft YaHei UI"),
            WindowStartupLocation=owner==null?WindowStartupLocation.CenterScreen:WindowStartupLocation.CenterOwner};
        if(owner!=null)w.Owner=owner;
        var stack=new StackPanel{Margin=new Thickness(26)};
        w.Content=new ScrollViewer{Content=stack,VerticalScrollBarVisibility=ScrollBarVisibility.Auto};
        stack.Children.Add(new Image{Source=w.Icon,Height=54,Width=54});
        stack.Children.Add(new TextBlock{Text=owner==null?"Lunagi 五邑 · 研发版":"使用与隐私",FontSize=22,FontWeight=FontWeights.Bold,
            HorizontalAlignment=HorizontalAlignment.Center,Margin=new Thickness(0,10,0,4)});
        foreach(string text in new[]{
            "这是非官方校园网助手。请仅使用本人获准使用的账号，遵守学校和运营商规定。连接可能中断，费用仍按套餐计算。",
            "认证时会向校园网认证系统发送账号凭据和设备、网络信息。五邑 HTTP 入口无法验证服务器身份，存在凭据被截获的风险。仅在可信校园网使用。",
            "记住密码会在本机加密保存凭据。请勿在公共电脑上启用。开机后台会在登录前联网，请勿同时运行旧版自动认证。",
            "本机保留近期连接事件和自选壁纸副本。反馈前请检查截图和日志。完整说明可在下方离线查看。"}){
            stack.Children.Add(new TextBlock{Text=text,FontSize=14,LineHeight=22,TextWrapping=TextWrapping.Wrap,Margin=new Thickness(0,12,0,0)});
        }
        var more=new Expander{Header="使用声明与隐私说明全文",Margin=new Thickness(0,16,0,14)};
        string details="";
        foreach(var file in new[]{"DISCLAIMER.md","PRIVACY.md"}){
            using(var input=Assembly.GetExecutingAssembly().GetManifestResourceStream(file))
                if(input!=null)using(var reader=new StreamReader(input))details+=reader.ReadToEnd()+"\n";
        }
        more.Content=new TextBlock{Text=details.Replace("# ",""),TextWrapping=TextWrapping.Wrap,LineHeight=21};
        stack.Children.Add(more);
        var buttons=new DockPanel();stack.Children.Add(buttons);
        if(owner==null){
            var exit=new Button{Content=new TextBlock{Text="退出",TextAlignment=TextAlignment.Center},Width=92,Height=42,Tag=new CornerRadius(10),Template=buttonSkin,Background=Brushes.WhiteSmoke};
            exit.Click+=delegate{w.DialogResult=false;};buttons.Children.Add(exit);
        }
        var ok=new Button{Content=new TextBlock{Text=owner==null?"我已了解，开始使用":"返回",TextAlignment=TextAlignment.Center},Height=42,Tag=new CornerRadius(10),Template=buttonSkin,
            Background=Brushes.SlateBlue,Foreground=Brushes.White,Margin=new Thickness(6,0,0,0)};
        ok.Click+=delegate{w.DialogResult=true;};buttons.Children.Add(ok);
        return w;
    }
    void About(){
        Header("关于","设置");
        Add(new Image{Source=ReadPhoto("Mark.png"),Width=88,Height=88},32);Add(T("Lunagi",25,ink,true,true));
        Add(T("Single 14 Diag 1   ·   初月 First Moon",14,muted,false,true));
        Hint("校园网连接工具，基于 EsurfingGo 开发。");

        Row("使用与隐私","\uE72E",()=>Notice(this).ShowDialog());
        Row("退出界面","\uE8BB",()=>{quit=true;Close();});
    }

    int pendingTrace;
    bool traceConnecting;
    long traceClock;
    static long Elapsed(long since){return (Stopwatch.GetTimestamp()-since)*1000/Stopwatch.Frequency;}
    void Feedback(Snapshot s){
        if(pendingTrace==0)return;
        bool end=traceConnecting?(s.Desired&&(s.State=="online"||s.State=="external")||s.State=="rejected"):(!s.Desired&&!s.Running);
        if(end){Journal.Gui(pendingTrace,traceConnecting,"displayed_"+(s.State=="external"?"public_not_owned":s.State=="online"?"owned_online":s.State=="rejected"?"rejected":"stopped"),Elapsed(traceClock));pendingTrace=0;}
    }
    void Update(Snapshot next){
        bool beat=next.Heartbeat>snap.Heartbeat&&snap.Heartbeat>0;
        var changed=snap.State!=next.State||snap.Running!=next.Running||snap.Desired!=next.Desired||snap.Message!=next.Message;
        bool redrawTray=badge==null||snap.State!=next.State||snap.Desired!=next.Desired||changed&&next.State=="waiting";
        if(changed){
            due=0;
            var match=System.Text.RegularExpressions.Regex.Match(next.Message,@"(\d+) 秒后");
            if(match.Success)due=DateTime.UtcNow.AddSeconds(int.Parse(match.Groups[1].Value)).Ticks;
            if(next.State=="idle"&&snap.Desired&&!cfg.Remember){pass.Clear();cfg.Password="";}
            if(next.State=="rejected"){pass.Clear();user.Text=cfg.User;}
        }
        bool restored=next.State=="online"&&snap.State!="online"&&snap.Desired;
        if(next.Logs==null)next.Logs=new string[0];snap=next;
        if(changed)SetCadence();
        if(changed&&page=="连接"&&!editing.IsVisible)Go("连接",true);else if(ForegroundVisible)RefreshTime();
        if(restored||beat)Ripple();if(restored)Notify("已连接校园网");
        if(developer&&changed&&snap.State=="idle"&&!snap.Running&&snap.Message.Contains("注销"))Notify(StatusText(snap,developer));
        Feedback(snap);
        if(tray==null)return;
        if(redrawTray){
            tray.Text="Lunagi · "+(snap.State=="online"?"在线":snap.State=="finishing"?"等待重连":snap.State=="external"?(developer?"网络已通 · 本机未认证":"网络已通"):snap.State=="waiting"?WaitingTitle(snap):snap.State=="checking"?"检查网络中":snap.Desired?"连接中":"未连接");
            using(var bmp=new D.Bitmap(32,32))using(var g=D.Graphics.FromImage(bmp)){
                g.SmoothingMode=D.Drawing2D.SmoothingMode.AntiAlias;g.DrawIcon(appIcon,new D.Rectangle(0,0,30,30));
                g.FillEllipse(D.Brushes.White,16,16,16,16);
                g.FillEllipse(snap.State=="online"?D.Brushes.SeaGreen:snap.State=="rejected"?D.Brushes.IndianRed:snap.Desired?D.Brushes.Orange:D.Brushes.Gray,18,18,12,12);
                var h=bmp.GetHicon();var icon=(D.Icon)D.Icon.FromHandle(h).Clone();DestroyIcon(h);tray.Icon=icon;if(badge!=null)badge.Dispose();badge=icon;
            }
        }
        if(snap.State=="online"||snap.State=="external"||(!snap.Desired&&snap.State!="rejected")){failed=DateTime.MinValue;alerted=false;}
        else if(failed==DateTime.MinValue)failed=DateTime.UtcNow;
        else if(!alerted&&(DateTime.UtcNow-failed).TotalMinutes>=3){alerted=true;tray.ShowBalloonTip(8000,"校园连接",developer?"已连续 3 分钟未恢复，请查看连接诊断。":"已连续 3 分钟未恢复，请检查网络连接和账号。",Forms.ToolTipIcon.Warning);}
    }
    [System.Runtime.InteropServices.DllImport("user32.dll")]static extern bool DestroyIcon(IntPtr handle);
    D.Icon appIcon,badge;
    void SetCadence(){
        var interval=TimeSpan.FromMilliseconds(!ForegroundVisible?5000:snap.State=="idle"&&snap.Running?250:1000);
        if(tick.Interval!=interval)tick.Interval=interval;
    }
    async void RefreshCadence(){
        SetCadence();Spin(ForegroundVisible);
        if(ForegroundVisible&&tick.IsEnabled)await Poll();
    }
    async Task Poll(){
        if(polling||busy||demo)return;polling=true;
        var previous=snap;
        try{
            string token=previous.LogToken;
            var next=installed||ControlClient.HasLocal?await Task.Run(()=>ControlClient.ReadStatus(installed,token)):new Snapshot();
            if(next.Logs==null&&next.LogToken==token)next.Logs=previous.Logs;
            if(!busy&&Object.ReferenceEquals(previous,snap))Update(next);
        }catch{if(!busy&&Object.ReferenceEquals(previous,snap))Update(new Snapshot{State="error",Message="后台暂时没有响应"});}
        finally{polling=false;}
    }
    async void Command(bool connect){
        if(demo||busy)return;
        if(connect&&(cfg.User==""||cfg.Password=="")){Go("账号");return;}
        busy=true;
        try{
            if(pendingTrace!=0){Journal.Gui(pendingTrace,traceConnecting,"superseded",Elapsed(traceClock));pendingTrace=0;}
            int trace=developer?(BitConverter.ToInt32(Guid.NewGuid().ToByteArray(),0)&0x7fffffff)|1:0;
            pendingTrace=trace;traceConnecting=connect;traceClock=Stopwatch.GetTimestamp();
            if(trace!=0)Journal.Gui(trace,connect,"click_accepted",0);
            var ack=await Task.Run(()=>ControlClient.Send(connect?"connect":"disconnect",connect?cfg:null,null,trace));
            if(trace!=0)Journal.Gui(trace,connect,"reply_received",Elapsed(traceClock));
            Update(ack);
            if(page!="连接")Go("连接");
        }catch(InvalidOperationException ex){TraceError();Notify(ex.Message);}catch{TraceError();Notify("后台暂时没有响应");}finally{busy=false;}
    }
    void TraceError(){if(pendingTrace!=0){Journal.Gui(pendingTrace,traceConnecting,"command_error",Elapsed(traceClock));pendingTrace=0;}}
    void Open(){Show();WindowState=WindowState.Normal;Activate();}
    async void Power(object sender,PowerModeChangedEventArgs e){if(e.Mode==PowerModes.Resume&&ControlClient.HasLocal)try{await Task.Run(()=>ControlClient.Send("check"));}catch{}}
    void Personal(object sender,UserPreferenceChangedEventArgs e){if(theme=="系统")Dispatcher.BeginInvoke(new Action(()=>{bool was=dark;Palette();if(was!=dark)Go(page,true);}));}
    internal MainWindow(Settings incoming,bool preview=false){
        demo=preview;installed=!demo&&App.Installed;cfg=incoming??Store.Read();
        user.Text=cfg.User;pass.Password=cfg.Password;remember=cfg.Remember;loginAuto=remember&&installed&&cfg.Automatic;
        Title="Lunagi Single 14 Diag 1 · 校园连接";Icon=ReadPhoto("Mark.png");
        WindowStyle=WindowStyle.None;AllowsTransparency=true;Background=Brushes.Transparent;ResizeMode=ResizeMode.NoResize;
        WindowStartupLocation=WindowStartupLocation.CenterScreen;
        double scale=Math.Min(1,Math.Min((SystemParameters.WorkArea.Height-18)/680,(SystemParameters.WorkArea.Width-8)/426));
        Width=426*scale;Height=680*scale;FontFamily=new FontFamily("Microsoft YaHei UI");FontSize=14;
        frame.Width=426;frame.Height=680;frame.Clip=new RectangleGeometry(new Rect(0,0,426,680),19,19);
        Content=new Viewbox{Child=frame};
        frame.Children.Add(wall);wall.Children.Add(wash);wall.Children.Add(skyArt);
        var random=new Random(72);
        for(int j=0;j<72;j++){
            double d=.4+random.NextDouble()*1.45;
            var dot=new System.Windows.Shapes.Ellipse{Width=d,Height=d,Fill=Brushes.White,Opacity=.3+random.NextDouble()*.65};
            Canvas.SetTop(dot,random.Next(4,160));Canvas.SetLeft(dot,random.Next(426));skyArt.Children.Add(dot);
        }
        skyArt.Children.Add(new System.Windows.Shapes.Path{Data=Geometry.Parse("M 323,78 A 14,14 0 1 1 305,98 A 14,14 0 0 0 323,78"),Fill=Brushes.White,Effect=new DropShadowEffect{Color=Colors.White,ShadowDepth=0,BlurRadius=14}});
        var header=new DockPanel{Height=52,VerticalAlignment=VerticalAlignment.Top,Margin=new Thickness(18,5,10,0)};
        titleBar=header;frame.Children.Add(header);
        foreach(int i in new[]{1,0,2}){
            bool close=i==1;var b=B(Glyph(i==2?"\uE713":close?"\uE711":"\uE921",Brushes.White,14),()=>{if(i==2)Go(page=="设置"?"连接":"设置");else if(close)Hide();else WindowState=WindowState.Minimized;},null,36);b.Width=38;b.Focusable=false;AutomationProperties.SetName(b,i==2?"设置":close?"隐藏到托盘":"最小化");DockPanel.SetDock(b,Dock.Right);header.Children.Add(b);
        }
        header.Children.Add(new Image{Source=Icon,Width=30,Height=30,Margin=new Thickness(0,0,8,0)});
        var brand=T("Lunagi",21,Brushes.White,true);brand.Effect=new DropShadowEffect{Opacity=.45,BlurRadius=10,ShadowDepth=1};header.Children.Add(brand);
        header.Background=Brushes.Transparent;header.MouseLeftButtonDown+=delegate{DragMove();};
        Point origin=new Point();double oldX=0,oldY=0;
        wall.MouseLeftButtonDown+=(sender,e)=>{
            if(!editing.IsVisible){DragMove();return;}
            if(e.ClickCount==2){x=y=.5;zoom=1;Crop();return;}
            origin=e.GetPosition(frame);oldX=x;oldY=y;wall.CaptureMouse();
        };
        wall.MouseMove+=(sender,e)=>{if(wall.IsMouseCaptured){var delta=e.GetPosition(frame)-origin;x=Math.Max(0,Math.Min(1,oldX-delta.X/240));y=Math.Max(0,Math.Min(1,oldY-delta.Y/150));Crop();}};
        wall.MouseLeftButtonUp+=delegate{if(wall.IsMouseCaptured){wall.ReleaseMouseCapture();}};
        var clipped=new Grid();clipped.Children.Add(frost);clipped.Children.Add(surface);
        panel.Child=clipped;frame.Children.Add(panel);clipped.SizeChanged+=delegate{clipped.Clip=new RectangleGeometry(new Rect(clipped.RenderSize),26,26);};
        scroll.Content=body;scroll.Margin=new Thickness(22,17,22,16);surface.Children.Add(scroll);
        Editor();
        curtain.Children.Add(drawerCard);drawerCard.Child=fields;frame.Children.Add(curtain);
        curtain.MouseLeftButtonDown+=(s,e)=>{if(e.OriginalSource==curtain)CloseDrawer();};
        KeyboardNavigation.SetTabNavigation(curtain,KeyboardNavigationMode.Cycle);
        toast.Child=message;toast.Background=Paint("#F0162334");toast.CornerRadius=new CornerRadius(14);toast.Padding=new Thickness(16,10,16,10);toast.Margin=new Thickness(22,34,22,0);toast.VerticalAlignment=VerticalAlignment.Top;toast.HorizontalAlignment=HorizontalAlignment.Center;message.Foreground=Brushes.White;message.TextWrapping=TextWrapping.Wrap;toast.Visibility=Visibility.Collapsed;frame.Children.Add(toast);
        hide.Tick+=delegate{hide.Stop();toast.Visibility=Visibility.Collapsed;};
        LoadLook();Go("连接");
        KeyDown+=(s,e)=>{if(e.Key==Key.Escape){if(drawer){CloseDrawer();return;}if(editing.IsVisible){FinishPhoto(false);return;}if(page=="连接")Hide();else Go(page=="服务"?serviceParent:page=="网卡"?"高级":page=="高级"?"网络":page=="账号"||page=="设置"?"连接":"设置");}};
        if(demo)return;
        appIcon=D.Icon.ExtractAssociatedIcon(Assembly.GetExecutingAssembly().Location);
        tray=new Forms.NotifyIcon{Text="Lunagi",Icon=appIcon,Visible=true};
        var delay=new DispatcherTimer{Interval=TimeSpan.FromMilliseconds(Forms.SystemInformation.DoubleClickTime)};
        delay.Tick+=delegate{delay.Stop();Quick();};
        tray.MouseClick+=(s,e)=>{if(e.Button==Forms.MouseButtons.Right)Quick();else delay.Start();};
        tray.DoubleClick+=delegate{delay.Stop();quick.IsOpen=false;Open();};
        SystemEvents.PowerModeChanged+=Power;SystemEvents.UserPreferenceChanged+=Personal;
        Closing+=(s,e)=>{if(busy||!quit){quit=false;e.Cancel=true;Hide();}};
        Closed+=delegate{tick.Stop();hide.Stop();delay.Stop();quick.IsOpen=false;SystemEvents.PowerModeChanged-=Power;SystemEvents.UserPreferenceChanged-=Personal;tray.Dispose();if(badge!=null)badge.Dispose();appIcon.Dispose();/* Local engine observes this GUI process handle, then logs out. */};
        IsVisibleChanged+=delegate{RefreshCadence();};
        StateChanged+=delegate{RefreshCadence();};
        tick.Tick+=async delegate{await Poll();};
        Loaded+=async delegate{await Poll();tick.Start();if(installed&&snap.Version!=""&&snap.Version!=App.Release)Notify("后台可更新，请前往设置查看");};
    }
#if PREVIEW
    internal static void Preview(string folder){
        try{
            var app=new Application();var w=new MainWindow(new Settings{Smart=true,User="",Password="",Automatic=false,Remember=false},true);
            w.ShowInTaskbar=false;w.WindowStartupLocation=WindowStartupLocation.Manual;w.Left=-6000;w.Top=-5000;w.Show();
            w.LoadPhoto("lake.jpg");w.theme="浅色";w.follow=true;w.x=w.y=.5;w.tint=.8;w.material=3;w.Palette();
            foreach(var name in new[]{"登录","连接","设置","账号","网络","高级","网卡","外观","诊断","服务","关于","路由器","夜间"}){
                if(name=="连接"){w.cfg.User="2026000123";w.cfg.Password="demoOnly";w.cfg.Remember=true;w.snap=new Snapshot{State="online",Desired=true,Installed=true,Message="已连接校园网",Network="以太网",Since=DateTime.UtcNow.AddMinutes(-84).Ticks,Heartbeat=DateTime.UtcNow.AddSeconds(-18).Ticks};w.Edit(w.cfg);}
                if(name=="账号")w.Go("连接",true);w.developer=name=="高级"||name=="诊断"||name=="网卡";w.router=name=="路由器";if(name=="夜间"){w.LoadPhoto("forest.jpg");w.theme="深色";w.Palette();}if(name!="账号")w.CloseDrawer();w.Go(name=="登录"||name=="夜间"?"连接":name=="路由器"?"网络":name,true);w.scroll.ScrollToTop();w.UpdateLayout();File.AppendAllText(Path.Combine(folder,"layout.txt"),name+" "+w.scroll.ScrollableHeight+Environment.NewLine);
                var bmp=new RenderTargetBitmap(426,680,96,96,PixelFormats.Pbgra32);bmp.Render(w.frame);
                var encoder=new PngBitmapEncoder();encoder.Frames.Add(BitmapFrame.Create(bmp));using(var stream=File.Create(Path.Combine(folder,name+".png")))encoder.Save(stream);
            }
            w.Go("连接",true);
            Action<Button> click=button=>{button.RaiseEvent(new RoutedEventArgs(Button.ClickEvent));w.UpdateLayout();};
            w.Go("设置");
            if(w.page!="设置")throw new Exception("Navigation failed");
            Func<string,Button> option=label=>w.body.Children.OfType<Button>().FirstOrDefault(b=>AutomationProperties.GetName(b).StartsWith(label));
            if(option("开机自动连接")==null||option("后台服务")!=null)throw new Exception("Startup settings");
            if(StatusText(new Snapshot{State="idle",Message="注销请求已获确认"},false)!="未连接"||!StatusText(new Snapshot{State="idle",Message="注销未确认"},false).Contains("未能确认"))throw new Exception("Logout status");
            if(w.developer||option("连接诊断")!=null)throw new Exception("Developer default");
            click(option("开发者模式"));
            if(option("连接诊断")==null)throw new Exception("Diagnostics inaccessible");
            click(option("开发者模式"));
            click(w.body.Children.OfType<Button>().First(b=>AutomationProperties.GetName(b).StartsWith("网络连接")));
            if(w.page!="网络"||w.router||option("高级设置")!=null)throw new Exception("Network page");
            click(w.body.Children.OfType<Button>().First(b=>AutomationProperties.GetName(b).StartsWith("通过路由器")));
            if(!w.router)throw new Exception("Router page");
            w.ShowAccount();
            if(!w.drawer||w.fields.Children.OfType<Button>().Any(b=>b.Content is TextBlock&&((TextBlock)b.Content).Text=="断开连接"))throw new Exception("Account actions");w.CloseDrawer();
            w.Go("设置");
            click(w.body.Children.OfType<Button>().First(b=>AutomationProperties.GetName(b).StartsWith("背景与外观")));

            w.body.Children.OfType<DockPanel>().SelectMany(d=>d.Children.OfType<Slider>()).First().Value=16;
            if(w.blur!=16)throw new Exception("Blur");
            Action<string> shot=label=>{w.UpdateLayout();var canvas=new RenderTargetBitmap(426,680,96,96,PixelFormats.Pbgra32);canvas.Render(w.frame);var png=new PngBitmapEncoder();png.Frames.Add(BitmapFrame.Create(canvas));using(var output=File.Create(Path.Combine(folder,label+".png")))png.Save(output);};
            w.EditPhoto("beach.jpg");w.Zoom(.25);shot("编辑");w.FinishPhoto(false);
            if(w.photo!="forest.jpg")throw new Exception("Photo rollback");
            w.Go("连接",true);w.Update(new Snapshot{Desired=true,State="waiting",Message="连接中断 · 30 秒后重试"});shot("重试");
            if(!w.elapsed.Text.Contains("秒后"))throw new Exception("Retry");
            w.ShowAccount();w.confirmForget=true;w.DrawAccount();w.CloseDrawer();
            if(w.cfg.User!="2026000123")throw new Exception("Forget cancelled");
            w.snap=new Snapshot{State="online",Desired=true,Installed=true,Message="已连接校园网",Since=DateTime.UtcNow.AddMinutes(-84).Ticks};
            for(int i=0;i<3;i++){w.Preset(i);w.Go("连接");shot(new[]{"晨汐","月澜","暮樱"}[i]);}
            File.WriteAllText(Path.Combine(folder,"smoke.txt"),"PASS navigation, network mode, account, custom slider, cancel photo, retry, cancel forget");
            var notice=Notice(null);
            notice.WindowStartupLocation=WindowStartupLocation.Manual;notice.Left=-5000;notice.Top=-5000;
            notice.ContentRendered+=delegate{
                var wrap=(StackPanel)((ScrollViewer)notice.Content).Content;
                var more=wrap.Children.OfType<Expander>().Single();
                if(!((TextBlock)more.Content).Text.Contains("DPAPI"))throw new Exception("Privacy resource missing");
                click(((DockPanel)wrap.Children[wrap.Children.Count-1]).Children.OfType<Button>().Last());
            };
            if(notice.ShowDialog()!=true)throw new Exception("Notice");
            var cache=Directory.CreateDirectory(Path.Combine(folder,Guid.NewGuid().ToString("N"))).FullName;
            var keep=Path.Combine(cache,Guid.NewGuid().ToString("N")+".png");
            var original=Path.Combine(cache,"original.png");
            foreach(var path in new[]{keep,original,Path.Combine(cache,Guid.NewGuid().ToString("N")+".png")})File.WriteAllText(path,"test");
            if(ClearCopies(cache,keep)!=1||!File.Exists(keep)||!File.Exists(original))throw new Exception("Cache cleanup");
            File.Delete(keep);File.Delete(original);Directory.Delete(cache);
            File.AppendAllText(Path.Combine(folder,"smoke.txt"),", privacy and cache");
            w.Close();app.Shutdown();
        }catch(Exception ex){File.WriteAllText(Path.Combine(folder,"error.txt"),ex.ToString());Environment.ExitCode=1;}
    }
#endif
}

