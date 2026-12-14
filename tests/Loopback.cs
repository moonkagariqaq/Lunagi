using System;
using System.Net;
using System.IO;
using System.Net.Security;

// Test process only. Pin the temporary loopback server certificate, without changing system trust.
class Loopback {
    static int Main(string[] args) {
        string pin=BitConverter.ToString(File.ReadAllBytes(args[0]));
        ServicePointManager.ServerCertificateValidationCallback=(sender,cert,chain,errors)=>{
            var r=sender as HttpWebRequest;
            return r!=null && r.RequestUri.Host=="127.0.0.1" && cert!=null &&
                (errors & ~SslPolicyErrors.RemoteCertificateChainErrors)==0 &&
                BitConverter.ToString(cert.GetRawCertData())==pin;
        };
        return Program.Main(new string[0]);
    }
}
