using System;
using System.Diagnostics;
using System.Text;

// Explicit developer action only. Reuse the same bound WAN reader as automatic
// router mode, without importing the account or starting a portable auth owner.
internal static class Router {
    internal static string Read(string adapter){
        try{
            string name=Convert.ToBase64String(Encoding.UTF8.GetBytes(adapter??""));
            var run=new ProcessStartInfo(ControlClient.PortableCore(),"--read-wan "+(name==""?"-":name)){
                UseShellExecute=false,CreateNoWindow=true,RedirectStandardOutput=true};
            using(var child=Process.Start(run)){
                if(!child.WaitForExit(7000)){child.Kill();return "";}
                return child.ExitCode==0?child.StandardOutput.ReadToEnd().Trim():"";
            }
        }catch{return "";}
    }
}
