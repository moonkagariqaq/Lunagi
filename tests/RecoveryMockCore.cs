using System;
using System.IO;
using System.Threading;
internal static class RecoveryMockCore {
    static void Main() {
        if (Console.ReadLine() == null) return;
        var file = Environment.GetEnvironmentVariable("CAMPUSLINK_RECOVERY_TEST_MARKER");
        int run = File.Exists(file) ? int.Parse(File.ReadAllText(file)) + 1 : 1;
        File.WriteAllText(file, run.ToString());
        Console.WriteLine("{\"type\":\"online\",\"message\":\"mock online\"}");
        if (run == 1 || run == 2) {
            Thread.Sleep(250);
            Console.WriteLine("{\"type\":\"reconnecting\",\"message\":\"mock recovery\"}");
            return;
        }
        Console.ReadLine();
        Console.WriteLine("{\"type\":\"heartbeat\",\"message\":\"mock late heartbeat\"}");
    }
}
