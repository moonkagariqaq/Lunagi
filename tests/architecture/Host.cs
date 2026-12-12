using System;
using System.Diagnostics;

class CheckHost {
#if HYBRID
    static Process worker;
    static string Check(string observation) {
        worker.StandardInput.WriteLine(observation);
        return worker.StandardOutput.ReadLine();
    }
#else
    static int failures;
    static string Check(string observation) {
        failures = observation == "ok" ? 0 : failures + 1;
        return failures >= 3 ? "retry" : "wait";
    }
#endif
    static void Main() {
        int pid = 0;
#if HYBRID
        worker = Process.Start(new ProcessStartInfo("check.exe") {
            UseShellExecute=false, RedirectStandardInput=true, RedirectStandardOutput=true
        });
        pid = worker.Id;
#endif
        if (Check("ok") != "wait") throw new Exception("first check");
        Console.WriteLine(pid);
        if (Console.ReadLine() == "start") {
            int retries = 0;
            for (int i = 0; i < 10000; i++) {
                string result = Check(i % 4 == 0 ? "ok" : "lost");
                if (result != (i % 4 == 3 ? "retry" : "wait")) throw new Exception("mismatch");
                if (result == "retry") retries++;
            }
            Console.WriteLine(retries);
            Console.ReadLine();
        }
#if HYBRID
        worker.StandardInput.Close();
        worker.WaitForExit();
        if (worker.ExitCode != 0) throw new Exception("worker failed");
        worker.Dispose();
#endif
    }
}
