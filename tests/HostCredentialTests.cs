using System;
using System.IO;

internal static class HostCredentialTests {
    static int writes;
    static void Require(bool value,string message) {
        if(!value)throw new Exception(message);
    }
    static void MustReject(Func<uint> service,Func<uint> peer) {
        int before=writes;
        try {
            ControlClient.WriteVerified(service,peer,()=>writes++);
        }catch(IOException) {
            Require(writes==before,"Rejected peer received a write");
            return;
        }
        throw new Exception("Unauthenticated peer was accepted");
    }
    static void VerifyWriteGate() {
        ControlClient.WriteVerified(()=>7,()=>7,()=>writes++);
        Require(writes==1,"Verified peer did not receive exactly one write");
        MustReject(()=>7,()=>8);
        MustReject(()=>7,()=>0);
        MustReject(()=>0,()=>0);
        int checks=0;
        MustReject(()=>++checks==1?7u:8u,()=>7);
        MustReject(()=>{throw new IOException("SCM lookup failed");},()=>7);
        MustReject(()=>7,()=>{throw new IOException("Pipe lookup failed");});
        Console.WriteLine("PASS verified write boundary");
    }
    static void VerifyEntryKind() {
        Require(Store.IsOrdinaryCredentialEntry(0x10,true),"Ordinary directory was refused");
        Require(Store.IsOrdinaryCredentialEntry(0x80,false),"Ordinary file was refused");
        Require(!Store.IsOrdinaryCredentialEntry(0x410,true),"Reparse directory was accepted");
        Require(!Store.IsOrdinaryCredentialEntry(0x400,false),"Reparse file was accepted");
        Require(!Store.IsOrdinaryCredentialEntry(0x10,false),"Directory accepted as settings file");
        Require(!Store.IsOrdinaryCredentialEntry(0x80,true),"File accepted as ancestor directory");
        Console.WriteLine("PASS credential path kind rules");
    }
    static void VerifyWindowsCleanup() {
        string folder=Path.Combine(Path.GetTempPath(),"Lunagi-host-test-"+Guid.NewGuid().ToString("N"));
        Directory.CreateDirectory(folder);
        string target=Path.Combine(folder,"settings.dat"), sibling=Path.Combine(folder,"keep.txt");
        try {
            File.WriteAllText(target,"synthetic fixture");
            File.WriteAllText(sibling,"not a credential file");
            Store.RemoveExactCredentials(target);
            Store.RemoveExactCredentials(target);
            Require(!File.Exists(target)&&File.Exists(sibling),"Cleanup did not target the exact file");
            Directory.CreateDirectory(target);
            bool refused=false;
            try{Store.RemoveExactCredentials(target);}catch(IOException){refused=true;}
            Require(refused&&Directory.Exists(target)&&File.Exists(sibling),"Cleanup accepted a directory");
            Console.WriteLine("PASS Windows exact-file cleanup on synthetic fixture");
        }finally {
            if(File.Exists(target))File.Delete(target);
            if(Directory.Exists(target))Directory.Delete(target);
            if(File.Exists(sibling))File.Delete(sibling);
            Directory.Delete(folder);
        }
    }
    static int Main(string[] args) {
        VerifyWriteGate();
        VerifyEntryKind();
        if(args.Length==1&&args[0]=="--windows-cleanup")VerifyWindowsCleanup();
        return 0;
    }
}
