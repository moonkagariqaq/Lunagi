using System;
using System.IO;
using System.Diagnostics;
using System.Windows;
using System.Globalization;

internal sealed partial class MainWindow {
    [STAThread] static void Main(string[] args){
        System.Threading.Thread.CurrentThread.CurrentCulture=CultureInfo.InvariantCulture;
        var proc=Process.GetCurrentProcess();
        var timer=Stopwatch.StartNew();
        if(args[0]=="core"){
            // Resource contains only zeros. Never launch the extracted file.
            App.ExtractCore(args[1]);
            double first=timer.Elapsed.TotalMilliseconds;
            timer.Restart();
            for(int i=0;i<5;i++) App.ExtractCore(args[1]);
            Report(proc,first,timer.Elapsed.TotalMilliseconds/5);
        }else{
            var app=new Application();
            var w=new MainWindow(new Settings{Automatic=false},true);
            w.ShowInTaskbar=false;w.Left=-6000;w.Top=-5000;
            w.WindowStartupLocation=WindowStartupLocation.Manual;
            w.Show();w.UpdateLayout();
            double first=timer.Elapsed.TotalMilliseconds;
            timer.Restart();
            for(int i=0;i<5;i++){w.Go("外观",true);w.UpdateLayout();w.Go("连接",true);w.UpdateLayout();}
            Report(proc,first,timer.Elapsed.TotalMilliseconds/5);
            w.Close();app.Shutdown();
        }
    }
    static void Report(Process p,double first,double repeat){
        p.Refresh();
        Console.WriteLine("{0:F3},{1:F3},{2},{3},{4:F3}",first,repeat,p.PrivateMemorySize64,p.PeakWorkingSet64,p.TotalProcessorTime.TotalMilliseconds);
    }
}
