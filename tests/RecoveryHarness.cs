using System;
using System.Diagnostics;
using System.IO;
using System.Threading;
internal static class RecoveryHarness {
    static void WaitFor(Func<bool> condition, int seconds, string failure) {
        var timer = Stopwatch.StartNew();
        while (timer.Elapsed.TotalSeconds < seconds) {
            if (condition()) return;
            Thread.Sleep(100);
        }
        throw new Exception(failure);
    }
    static int Main() {
        string marker = Path.Combine(Path.GetTempPath(), "CampusLink-test-" + Guid.NewGuid() + ".txt");
        Environment.SetEnvironmentVariable("CAMPUSLINK_RECOVERY_TEST_MARKER", marker);
        try {
            using (var engine = new AuthEngine(false,marker+".dir")) {
                engine.Start();
                engine.Connect(new Settings { User="mock", Password="mock" });
                WaitFor(() => File.Exists(marker) && File.ReadAllText(marker) == "2", 42, "The supervisor did not restart the failed core.");
                WaitFor(() => !engine.Read().Running && engine.Read().State == "waiting", 6, "Supervisor should be waiting before its next retry.");
                engine.Disconnect();
                Thread.Sleep(6500);
                if (File.ReadAllText(marker) != "2" || engine.Read().Desired || engine.Read().State != "idle")
                    throw new Exception("Manual disconnect failed to cancel the pending retry.");
                engine.Connect();
                WaitFor(() => engine.Read().State == "online", 6, "Manual connect did not resume.");
                engine.Disconnect();
                WaitFor(() => !engine.Read().Running, 6, "Core did not stop after manual disconnect.");
                if (engine.Read().State != "idle") throw new Exception("A late heartbeat overwrote the disconnected state.");
            }
            Console.WriteLine("PASS: automatic restart, manual retry cancellation, and late-heartbeat guard.");
            return 0;
        } catch (Exception e) {
            Console.Error.WriteLine(e.Message);
            return 1;
        } finally { if (File.Exists(marker)) File.Delete(marker); }
    }
}
