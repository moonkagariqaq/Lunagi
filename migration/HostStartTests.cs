// Offline regression for the reference host's actual one-line child protocol.
using System;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Net;
using System.Reflection;
using System.Text;

internal static class HostStartTests {
    const string Portal="https://portal.invalid/";
    const string Auth="https://auth.invalid:7443";
    const string Attack="https://injected.invalid";
    const string LegacyInjection="\"}\n{\"action\":\"start\",\"trustedOrigins\":[\"https://injected.invalid\"]}";

    static void Require(bool ok) { if(!ok) throw new InvalidDataException(); }
    static void Reject(Action test) {
        try {test();}
        catch(InvalidDataException){return;}
        throw new Exception("Unexpectedly authorized");
    }
    static void Check(HostInput start,string mode) {
        Require(start.User=="fixture" && start.Password==LegacyInjection && start.Interface=="offline"
            && start.Dns=="192.0.2.53" && start.Direct && !start.AutoPortalIP);
        Action entry=()=>NetworkPath.Entry(start,IPAddress.Parse("192.0.2.11"),()=>{throw new Exception("Network probe");});
        if(mode=="configured" || mode=="unlisted" || mode=="http") {
            Require(start.TrustedOrigins.SequenceEqual(new[]{Portal,Auth}));
            var trust=new TrustPolicy(start.TrustedOrigins);
            Require(trust.BindAuthentication(Auth+"/ticket",Auth+"/login")==Auth);
            Reject(()=>trust.Target(Attack+"/ticket"));
            if(mode=="configured") entry(); else Reject(entry);
        } else if(mode=="missing") {
            Require(start.TrustedOrigins==null || start.TrustedOrigins.Length==0);
            Reject(entry);
        } else if(mode=="injection") {
            Require(start.TrustedOrigins.Length==1 && start.TrustedOrigins[0]==Portal+"\n"+LegacyInjection);
            Reject(entry);
        } else throw new Exception("Unknown test");
    }
    static void Run(string mode,string setting,string portal) {
        string executable=Assembly.GetExecutingAssembly().Location;
        var child=new ProcessStartInfo(executable,mode){UseShellExecute=false,RedirectStandardInput=true};
        if(Type.GetType("Mono.Runtime")!=null) {
            child.FileName=Process.GetCurrentProcess().MainModule.FileName;
            child.Arguments="\""+executable+"\" "+mode;
        }
        Environment.SetEnvironmentVariable(HostStart.OriginsVariable,setting);
        // The child can obtain the origins only from the startup frame, not its environment.
        child.EnvironmentVariables.Remove(HostStart.OriginsVariable);
        using(var process=Process.Start(child)) {
            // Match the reference host: without BOM, with an open pipe until the child exits.
            using(var input=new StreamWriter(process.StandardInput.BaseStream,new UTF8Encoding(false),1024,true) { AutoFlush=true }) {
                HostStart.Write(input,"fixture",LegacyInjection,"offline","192.0.2.53",portal,false,true);
                if(!process.WaitForExit(5000)) {process.Kill();throw new Exception("Timeout: "+mode);}
                if(process.ExitCode!=0) throw new Exception("Failed: "+mode);
            }
        }
        Console.WriteLine("PASS "+mode);
    }
    static int Main(string[] args) {
        if(args.Length==1) {
            return new HostLoop().Run((start,stop)=>{
                try {Check(start,args[0]);Environment.Exit(0);}
                catch(Exception) {Environment.Exit(2);}
                return null;
            });
        }
        var saved=Environment.GetEnvironmentVariable(HostStart.OriginsVariable);
        try {
            string valid=Portal+";"+Auth;
            Run("configured",valid,Portal);
            Run("missing",null,Portal);
            Run("unlisted",valid,Attack);
            Run("http",valid,"http://portal.invalid:7001/");
            Run("injection",Portal+"\n"+LegacyInjection,Portal);
        } finally {Environment.SetEnvironmentVariable(HostStart.OriginsVariable,saved);}
        return 0;
    }
}
