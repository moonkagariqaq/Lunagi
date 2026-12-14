# Prototype I 宿主迁移准备

认证原型在独立分支 moonlight-prototype-i，验证用参考宿主取自第五阶段 4c9f0b1。正式服务、UI、路由监视及恢复策略均未改动。MigrationAdapter.exe 是候选子进程，禁止将模拟结果用于认定真实认证已兼容。

## 管道契约

UTF-8 每行一个 JSON 对象。首行 action=start，字段 user、password、interface、dns、portal、autoPortalIP、direct、可选 trustedOrigins（字符串数组）。后续 action=check 触发复查，action=stop 或 EOF 请求结束。凭据仅通过标准输入交付。输出 type、message、time（HH:mm:ss）。事件如下。

- status、external、online、checking、heartbeat、reconnecting 表示会话进度。external 保留进程等待复查。
- login_attempt 在登录 POST 前发出，rejected 表示明确拒绝，error 表示其他失败。
- schedule 的 message 为秒数，idle、busy 携带递增序号，stopped 报告 confirmed 或 unconfirmed。
- 宿主继续负责进程监督、重试退避及取消。适配范围限于宿主调用的会话接口。

## 断网判断

第四阶段的进程无响应检测与上游断网分开处理。核心仍响应时，进程看门狗无法判定校园会话失联。在线循环约每秒采样一次。所选接口连续两次断开或失去 IPv4 后交还宿主重连。Windows 全局 Internet 状态从可达转为持续不可达时提前一次会话心跳，冷却 60 秒。一次失败等 15 秒复查，连续失败才交还宿主。多网卡可能掩盖上游故障。无系统提示时仍依赖计划心跳或手动复查。

Results.txt 从注入模拟故障开始计时，signal_ms 为首次状态响应，waiting_ms 为宿主进入等待重试，total_ms 包含后续收尾。未计入真实系统提示延时和网络请求开销。未测真实断网改善幅度。

## 复现与边界

在源码根目录用 Windows PowerShell 执行 ./migration/Build.ps1。运行 ./migration/Test.ps1 -Phase5Repo <含上述提交的本地仓库路径>。脚本在临时目录提取宿主源码，隔离配置和网卡选择，使用真实 AuthEngine 非服务模式及共享 HostLoop 的模拟核心。未安装服务，未验证真实网络、真实网卡事件或服务控制管理器。

原始第五阶段宿主未传 trustedOrigins。独立研发分支的 `trusted-origins-host.patch` 只替换参考宿主的启动消息发送行，改为调用 `HostStart.cs`。`Test.ps1` 在临时副本应用补丁并编译该文件，不修改产品仓库或安装服务。

参考宿主可从其**进程环境**读取运营人员独立核实后显式配置的 `LUNAGI_TRUSTED_ORIGINS`。格式为分号分隔的 HTTPS 源（协议、主机、非默认端口；不填端点路径、查询，不加空格）。入口和认证源不同时都需列出。仅作为隔离示例，在同一个 PowerShell 窗口启动参考宿主前可设置：

```powershell
$env:LUNAGI_TRUSTED_ORIGINS = 'https://portal.invalid;https://auth.invalid:7443'
```

例中的域名不可用于真实认证。交互式进程继承当前终端设置；已启动的 Windows 服务不继承该终端变量，本轮不配置或启动服务。不设置或设为空时没有可信源；不从门户、路由线索或控制指令补全。原有来源/同源检查和 TLS 证书验证保持不变，HTTP 7001 仍拒绝。此项仅补齐宿主配置传递，不能代替运营商提供可验证的入口。

运行 `./migration/TestHostStart.ps1` 可离线验证实际启动帧写入端与适配器读入端，覆盖有效显式配置、缺配置、未授权入口、明文入口及换行注入。

## 网络适配

宿主选定网卡后按名称唯一匹配，使用首个有效 IPv4 绑定 UDP 和 TCP 源地址。由 Windows 路由表决定实际出口。优先使用宿主 dns，缺省取所选接口的 IPv4 DNS。仅支持 UDP A 及同包顺序 CNAME，取第一个可用地址。未提供 TCP DNS 回退、IPv6 或多地址轮询。HTTPS 使用原始 Host 和证书指纹索引，未放宽证书验证。

仅在已授权 HTTPS 入口、私网自动模式且缺少手工或宿主 WAN 时尝试两个原有 HTTP generate_204 地址。只读取 3xx Location 的 IPv4 参数，不跟随跳转，不提交凭据，不执行网页脚本，不依据 HTTP 204 判定已认证。智能模式可回落本机地址，路由器自动模式缺少 WAN 则停止本次尝试。第五阶段默认 HTTP 入口仍不能直接投入真实认证。

运行 ./migration/TestNetwork.ps1 验证网卡选择、模拟地址参数和回环 DNS、TCP、TLS ClientHello。未测试真实校园网或多网卡物理出口。
