using System;
using System.Text;
using System.Threading;
public static class Mock {
   public static void Main() {
      Console.OutputEncoding = new UTF8Encoding(false);
      string request=Console.ReadLine();if(request==null)return;
      string mode = Environment.GetEnvironmentVariable("CL_SIM");
      if(mode=="switch"&&!request.Contains("latest"))mode="reject";
      if(mode=="reject"){Console.WriteLine("{\"type\":\"rejected\",\"message\":\"denied\"}");return;}if(mode=="timeout"){
         Console.WriteLine("{\"type\":\"error\",\"message\":\"登录失败；请检查网络或协议兼容性。\"}");
         return;
      }
      if(mode=="external"){
         Console.WriteLine("{\"type\":\"status\",\"message\":\"正在认证……\"}");
         Console.WriteLine("{\"type\":\"external\",\"message\":\"当前网络已联网，但尚未由本客户端认证。\"}");
         Console.ReadLine();
         return;
      }
      Console.WriteLine("{\"type\":\"online\",\"message\":\"online\"}");
      if(mode=="silent"){
          while(true){
              var line=Console.ReadLine();
              if(line==null||line.Contains("stop"))return;
          }
      }
      Console.ReadLine();
      if(mode=="check"){Console.WriteLine("{\"type\":\"heartbeat\",\"message\":\"ok\"}");Console.ReadLine();}Thread.Sleep(150);
      Console.WriteLine("{\"type\":\"heartbeat\",\"message\":\"late heartbeat\"}");
   }
}
