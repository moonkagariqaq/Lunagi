# Moonlight Prototype I

## 兼容性修订 2026-12-14

保留原有显式 TicketUrl / LoginUrl 方式。可改用 PortalUrl，三者不得混用。PortalUrl 必须在本地 TrustedOrigins 内且为 HTTPS；GET 后只读取带校园标记的 ticket-url 和 auth-url，两者也必须满足本地信任策略。支持 CDATA。网卡、出口地址等数据仍由调用方给定，未从页面推断。登录模式不自动访问 HTTP。

运行 Moonlight-I.exe --inspect-portal 时从标准输入读取至 EOF，最多 262144 字符。只报告两种传输协议及 authority 是否一致，不联网、不打印 URL、不授予信任。不要持久保存原始门户页面。

可选 CertificateSha256 为 JSON 字典，键为每个 HTTPS 源的规范形式（不含结尾斜杠，省略默认端口），值为经独立可信渠道获得的服务器叶证书 DER 的 64 位十六进制 SHA-256。配置后所有访问的源都必须有条目。仍要求 Windows 校验证书链和主机名。证书轮换需要同步更新。未配置时维持系统证书验证和本地源限制。没有从未验证的网络响应自动学习指纹。

协商阶段接受 HTTP 状态 200 配合 Error-Code 200 的算法材料。取票阶段仅对已支持的同一算法更新允许一次无密码重试，沿用会话标识及服务器。未知算法、循环更新、登录时收到更新均停止。未实现动态算法切换。

## 现场证据与范围

已有校园连接保持运行。官方 detect.html 返回 HTML，本次未得到票据配置。已有 index.cgi 入口返回 4410 字节，原型离线解析输出 ticket=http login=http sameAuthority=True identity=unverified。返回票据 URL 只有 wlanacip，没有 wlanuserip；未伪造出口地址。独立现场探测仅向已知同源票据端点发出一次零算法 ID 协商，采用随机 Client-ID，未发送账号、密码、MAC 或票据。返回 HTTP 200、Error-Code 200、24738 字节、两个字段长度 64 和 36、版本位 2、算法 DF4FF2CD-3387-4377-9A91-E90E05081073。此响应未经认证，不能据此证明来源、后续算法或服务稳定性。没有存储或执行模块，没有取票、登录、心跳或注销。上述 HTTP 探测独立于成品登录模式。

已存公开参考 BadGhost520/ESurfingClient-CVersion 5a60652，DialerNet.c 的票据更新分支支持 Error-Code 200 的解释。DialerTicket.c 将本次标识列入既往报错列表，不能据此判定本站结果或推断算法。未复制该列表，未枚举算法。

本轮 14 个隔离场景中 untrusted、http、pinnedSelfSigned、missingPin 由成品执行，其他由相同源码和本机测试入口执行。验证了证书拒绝和缺少指纹的失败路径，未获得运营方可信证书测试指纹正向匹配。测试不证明真实登录。仍需运营方可核验的认证入口或受支持的服务端身份验证机制，以及独立确认的算法兼容向量。



独立 Windows x64 控制台实验核心，运行依赖系统 .NET Framework 4.8。尚未集成宿主。仅用于隔离测试，请勿提交真实凭据。没有界面，双击后会等待读取标准输入。

## 复现测试

解压源码后，在普通 PowerShell 中运行 ./Build.ps1，再运行 python tests/test.py。测试依赖 Python 3.12 和 PATH 中的 OpenSSL 3。每次创建临时证书和本机 TLS 模拟服务器。成品执行的四个场景见上文。其余测试以相同源码和 tests/Loopback.cs 编译临时测试入口，仅信任本轮本机证书，不修改系统。Python 端使用 OpenSSL 独立执行 AES，协议常量由两端共享。测试结果不等于真实校园网兼容性。

## 输入与事件

UTF-8 兼容的 ASCII JSON，非 ASCII 字符建议用 JSON Unicode 转义。每行一个对象。首行格式可参考 tests/test.py 的 cfg。由可信调用方明确提供 TrustedOrigins（HTTPS 源数组）、TicketUrl、LoginUrl、User、Password、IP、Gateway、Mac，可选 SchoolId、Domain、Area。只从 stdin 输入。不得根据不可信门户自动填充信任列表。信任列表限定源，证书链及主机由系统校验。仅使用 TLS 1.2，无重定向，无代理。

认证成功产生 online 和 schedule。宿主在到期时发送 {"action":"check"}，收到 heartbeat 和更新的 schedule。发送 {"action":"stop"} 或关闭输入触发注销。仅收到成功回执时报告 confirmed。失败输出 error 和阶段，退出码 1，错误时不保证远端会话清除。无凭据落盘逻辑，托管字符串无法保证即时擦除。

## 范围

只处理已知双层 AES-CBC 兼容样例 CAFBCBAD-B6E7-4CAB-8A67-14D39F00CE1E。公开常量来自 xxmod/EsurfingGo，许可见 EsurfingGo-MIT.txt。此历史算法并非已证实的本站 Windows 算法。只读两段协商头，不解析 PE、不加载模块、不枚举候选。业务加密与 MD5 校验不承担服务器身份认证。未实现 HTTP 认证、自动发现、网卡绑定、短信、定时调度或重连。原宿主与冻结分支保持不变。此处是独立测试接口，不能覆盖产品核心。

