# Moonlight Prototype I

独立 Windows x64 控制台实验核心，运行依赖系统 .NET Framework 4.8。尚未集成宿主。仅用于隔离测试，请勿提交真实凭据。没有界面，双击后会等待读取标准输入。

## 复现测试

解压源码后，在普通 PowerShell 中运行 ./Build.ps1，再运行 python tests/test.py。测试依赖 Python 3.12 和 PATH 中的 OpenSSL 3。每次创建临时证书和本机 TLS 模拟服务器。前两项直接使用成品验证证书与 HTTP 拒绝。其余测试以相同源码和 tests/Loopback.cs 编译临时测试入口，仅信任本轮本机证书，不修改系统。Python 端使用 OpenSSL 独立执行 AES，协议常量由两端共享。测试结果不等于真实校园网兼容性。

## 输入与事件

UTF-8 兼容的 ASCII JSON，非 ASCII 字符建议用 JSON Unicode 转义。每行一个对象。首行格式可参考 tests/test.py 的 cfg。由可信调用方明确提供 TrustedOrigins（HTTPS 源数组）、TicketUrl、LoginUrl、User、Password、IP、Gateway、Mac，可选 SchoolId、Domain、Area。只从 stdin 输入。不得根据不可信门户自动填充信任列表。信任列表限定源，证书链及主机由系统校验。仅使用 TLS 1.2，无重定向，无代理。

认证成功产生 online 和 schedule。宿主在到期时发送 {"action":"check"}，收到 heartbeat 和更新的 schedule。发送 {"action":"stop"} 或关闭输入触发注销。仅收到成功回执时报告 confirmed。失败输出 error 和阶段，退出码 1，错误时不保证远端会话清除。无凭据落盘逻辑，托管字符串无法保证即时擦除。

## 范围

只处理已知双层 AES-CBC 兼容样例 CAFBCBAD-B6E7-4CAB-8A67-14D39F00CE1E。公开常量来自 xxmod/EsurfingGo，许可见 EsurfingGo-MIT.txt。此历史算法并非已证实的本站 Windows 算法。只读两段协商头，不解析 PE、不加载模块、不枚举候选。业务加密与 MD5 校验不承担服务器身份认证。未实现 HTTP 认证、自动发现、网卡绑定、短信、定时调度或重连。原宿主与冻结分支保持不变。此处是独立测试接口，不能覆盖产品核心。
