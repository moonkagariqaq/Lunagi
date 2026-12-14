using System;
using System.IO;

class Test {
    static void Reject(string label, Action action) {
        try { action(); }
        catch (InvalidDataException) { Console.WriteLine("PASS " + label); return; }
        throw new Exception("Expected rejection: " + label);
    }
    static void Accept(string label, Func<bool> action) {
        if (!action()) throw new Exception("Expected acceptance: " + label);
        Console.WriteLine("PASS " + label);
    }
    static void Main() {
        const string a = "https://auth.example";
        const string b = "https://portal.example";
        const string otherPort = "https://auth.example:444";
        var trust = new TrustPolicy(new[] { a, b, otherPort });
        var origin = trust.BindAuthentication(a+"/ticket", a+"/login");
        Accept("same authority with explicit default port",
            () => trust.SessionTarget("https://AUTH.example:443/keep", origin).Host == "auth.example");
        Accept("separate configured discovery", () => trust.Target(b+"/start").Host == "portal.example");
        Reject("split ticket and login despite trust list", () => trust.BindAuthentication(a+"/ticket", b+"/login"));
        Reject("session transfer despite trust list", () => trust.SessionTarget(b+"/keep", origin));
        Reject("different port despite trust list", () => trust.SessionTarget(otherPort+"/keep", origin));
        Reject("HTTP", () => trust.Target("http://auth.example:7001/ticket"));
        Reject("unlisted authority", () => trust.Target("https://other.example/login"));
        Reject("empty trust", () => new TrustPolicy(null).Target(a+"/auth"));
        Reject("userinfo", () => trust.Target("https://user@auth.example/auth"));
        Reject("fragment", () => trust.Target(a+"/auth#part"));
        Reject("URI backslash", () => trust.Target(a+"/a\\b"));
        Reject("literal control", () => trust.Target(a+"/a\nb"));
        Reject("endpoint supplied as authority", () => new TrustPolicy(new[]{a+"/login"}));
    }
}
