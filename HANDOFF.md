# Moonlight Prototype I：认证源站边界补丁

基线：用户提供的独立 C# 原型 abc3fe8a1948f2a2443371e1af056c34b9519ce9。未改 Lunagi 产品。未增加新算法、动态加载、HTTP 凭据路径。

## 改了什么

- 可信 HTTPS 门户仍可与认证分离。但票据和登录现在必须使用同一个显式允许的 HTTPS 源站（主机、端口、协议）。已登录后的心跳、注销也必须留在这个源站；门户或服务器不能借由另一条已允许的来源扩大授权。
- 保留系统 TLS 校验、可选的外部提供的证书指纹限制和禁止自动重定向；没有把 HTTP 探测、组件签名或算法标识当作认证对端凭据。
- 这条收紧的跨源站策略不是对校园现网兼容性的声明。如果受支持部署需要跨源站委托，应由独立、可信的运营方依据定义明确角色，而不是信任门户中的任意地址。

## 官方样本交叉核对

三个组件的 SHA-256 与随附 Evidence.csv 匹配；离线解析均为 x86 PE，嵌入 PKCS#7 中可读出中数通代码签名证书。这是文件发行者的证据，不是 Windows 信任链验收结果，更不是服务器或下发容器的身份。未执行这些二进制。

SelfDebugDll.dll 确实导入 WinHTTP；本地静态报告记录其 ZSM 下载诊断比较声明长度和实际收到的长度。这只支持“传输长度检查”，不等于容器验签。研究包记录把 ServerModule.dll 指向界面和服务的本地管道桥接；生产侧 ESurfingSvr.exe 允许动态解析依赖，静态导入表不能排除其他验证方式。本包没有 DialServer.zxm 与 PortalServer.zxm 内容或生产验证调用的证据，因此没有证实官方 7001 对端或动态容器的根信任。

## 已在云端验证

- 用 Roslyn C# 5 对 Microsoft .NET Framework 4.8 reference assemblies 编译了完整原型和 Windows loopback harness；未在 Windows 执行这两个二进制。
- 独立运行实际 TrustPolicy 源码的 13 项 .NET 8 测试，通过 13 项。
- Windows 测试脚本已加 `splitTrusted` 和 `trustedForeign`，当前共 16 项，尚未在 Windows 运行；Python 语法检查通过。

## 交给本地 Codex

1. 只在独立原型的新临时工作区解包，不覆盖正式 Lunagi 或 Moonlight VI。运行 `.\Build.ps1`，然后运行 `python tests/test.py`。两项新增断言分别是“已列入信任清单的不同票据/登录源站也不发送请求”和“心跳源站不得被转移到另一个已列入清单的源站”。
2. 对本机新构建的 `Moonlight-I.exe` 做 Defender 扫描，记录版本、时间和结果；不要改防护设置。
3. 校园网验证现阶段只沿用无凭据观测。若归档中已有生产认证/门户模块的只读分析，补充校验点与公钥/证书来源；没有可信对端证据，不拿真实账号试 HTTP 登录。
