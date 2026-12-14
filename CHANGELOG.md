# Lunagi 研发历史

截至 2026-12-14。按研发路线整理，表内标签统一加 `moonlight/` 前缀。实验标签仅定位原提交。数字来自各阶段留存记录，测试环境和夹具随版本变化。

## 产品基线

CampusLink 从 v2.0.0 的源码与上游声明起步，v2.0.1 加入 Windows 自动打包。3.1 初月引入 WPF 三主题并保留 CampusLink 兼容性。v3.1.1（`d8237e4`）缩减认证诊断，补充隐私控制说明。

## Moonlight I–V 与查看器

| 分支 | 提交 · 标签后缀 | 变化与验证 |
|---|---|---|
| [moonlight](https://github.com/moonkagariqaq/Lunagi/tree/moonlight) | [`7949108`](https://github.com/moonkagariqaq/Lunagi/commit/7949108a332c07e59482a31cb0a47bcdff51abff) · i | 按需唤醒空闲会话，拒绝过期启动，仅清除匹配的凭据。 |
| [moonlight-phase2](https://github.com/moonkagariqaq/Lunagi/tree/moonlight-phase2) | [`ca6530b`](https://github.com/moonkagariqaq/Lunagi/commit/ca6530b90025781b470ff58d34e4d795cf1ae6c9) · ii | 引入会话监督和心跳调度，限制资源复制。[隔离测量](https://github.com/moonkagariqaq/Lunagi/tree/moonlight-phase2/tests/metrics)使用无网络模拟核心。 |
| [moonlight-phase3](https://github.com/moonkagariqaq/Lunagi/tree/moonlight-phase3) | [`11190ee`](https://github.com/moonkagariqaq/Lunagi/commit/11190ee295f8f5f11e760856ff67f6faeb18934f) · iii | 建立耐久与故障计时夹具。31 次静默样本的参考计时约 390–392 秒，不能当作恢复上限。 |
| [moonlight-phase4](https://github.com/moonkagariqaq/Lunagi/tree/moonlight-phase4) | [`d02ebb5`](https://github.com/moonkagariqaq/Lunagi/commit/d02ebb5744a99b23ad235e3342be14fa5b77ede7) · iv-harness | 先改夹具，逐次核对恢复与模拟端请求数。 |
| [moonlight-phase4](https://github.com/moonkagariqaq/Lunagi/tree/moonlight-phase4) | [`ac43d94`](https://github.com/moonkagariqaq/Lunagi/commit/ac43d94fb5ba6d802c6f6a84a7e994a36db3f2cf) · iv | 等待循环上报本地进度序号。模拟时钟下，心跳间隔 180 秒时，空闲假死触发由 390 秒降至约 20 秒，不含退出与重登。详见[实验条件](https://github.com/moonkagariqaq/Lunagi/blob/ac43d94/tests/endurance/Phase4.md)。 |
| [moonlight-phase5](https://github.com/moonkagariqaq/Lunagi/tree/moonlight-phase5) | [`4c9f0b1`](https://github.com/moonkagariqaq/Lunagi/commit/4c9f0b1c1ffcd030ab23cc4793093c4125eef1d3) · v | 阻止跨源凭据重放和重定向降级。初始 HTTP 入口的身份验证仍未解决。 |
| [moonlight-inspector](https://github.com/moonkagariqaq/Lunagi/tree/moonlight-inspector) | [`0e59e60`](https://github.com/moonkagariqaq/Lunagi/commit/0e59e60ea27562b144bee8841426a00a84d05f6c) · inspector | 从 V 分出独立查看器，查看本地网络和发行摘要，不执行认证。 |

## Moonlight VI 与 Research（仅记载）

- **VI** · 本地 `ed2ffa9` 实验认证流程和隔离 TLS 生命周期，`798398e` 复核 ZSM 来源、收紧 PE32 解析与 TLS 端点委托范围。Defender 告警未解除，分支冻结，未确认真实联网。未发布该历史、样本或构建物。
- **Research** · 对照 Windows 客户端 V3.5.68.25011401 的静态资料与独立现场观测。现场设备版本未确认一致。网络恢复后需要手动点击登录，原记录 409.357 秒的自动恢复标记作废。现场没有足够证据确认协商帧前缀或认证服务器身份。仅保留结论，官方组件、原始记录及提取材料不随仓库分发。

## Prototype I 与迁移准备

独立 Git 根，未合入产品。**新 C# 核心尚未通过真实认证验收。**

| 分支 | 提交 · 标签后缀 | 变化与验证 |
|---|---|---|
| [prototype-i](https://github.com/moonkagariqaq/Lunagi/tree/prototype-i) | [`39172b4`](https://github.com/moonkagariqaq/Lunagi/commit/39172b45826cb4ad5671e44a10eeaaa2c9fc0573) · prototype-i-1 | 独立 .NET Framework 4.8 核心，建立票据、会话和隔离 TLS 测试。 |
| [prototype-i](https://github.com/moonkagariqaq/Lunagi/tree/prototype-i) | [`abc3fe8`](https://github.com/moonkagariqaq/Lunagi/commit/abc3fe8a1948f2a2443371e1af056c34b9519ce9) · prototype-i-2 | 处理门户 CDATA、有限次票据更新和可信 TLS 源站，支持叶证书指纹限制。 |
| [prototype-i](https://github.com/moonkagariqaq/Lunagi/tree/prototype-i) | [`39a9a95`](https://github.com/moonkagariqaq/Lunagi/commit/39a9a959d067b435ed856b9f88ac38e09e5d895c) · prototype-i-3 | 对照 C 参考程序验证双层 AES，新增 Windows 配置，绑定会话源站。独立 TrustPolicy 测试通过 13/13。 |
| [prototype-i](https://github.com/moonkagariqaq/Lunagi/tree/prototype-i) | [`afb4273`](https://github.com/moonkagariqaq/Lunagi/commit/afb4273d7119ca7d2611796e1b93aa35fc25b176) · prototype-i-4 | 严格解析 001 帧，区分本地停止与服务端注销确认。9 项[差异实验](https://github.com/moonkagariqaq/Lunagi/blob/afb4273/Differential.md)中，两种错误前缀场景各自由 1 次模拟登录降为 0。 |
| [migration-prep](https://github.com/moonkagariqaq/Lunagi/tree/migration-prep) | [`df6d5b0`](https://github.com/moonkagariqaq/Lunagi/commit/df6d5b0682960589aa5a52f07f50a1888c299af6) · migration-prep | 以 V 的宿主为对照，准备管道 IPC、提前链路复查与隔离监督，未替换产品服务。 |
| [migration-prep](https://github.com/moonkagariqaq/Lunagi/tree/migration-prep) | [`fd899f9`](https://github.com/moonkagariqaq/Lunagi/commit/fd899f9f2253185389440526268cb4a297d651fc) · network-ipv4 | 将 TCP、UDP 和 DNS 绑定到所选 IPv4，从门户重定向读取地址提示。回环验证范围见[网络契约](https://github.com/moonkagariqaq/Lunagi/blob/fd899f9/migration/Contract.md)，物理出口未验。 |

## 来源与分发范围

产品依赖和照片来源见 [NOTICE](NOTICE.txt) 与 [许可证目录](licenses/)。ZSM 参考文件在 ESurfingClient-CVersion 的 esurfingclient/app/src/cipher/algo/windows/win_zsm.c。原型保留 [EsurfingGo MIT 声明](https://github.com/moonkagariqaq/Lunagi/blob/prototype-i/EsurfingGo-MIT.txt)，新增配置的公开参数来自 ESurfingClient-CVersion 的 5a60652，随对应提交保留 [Apache 2.0](https://github.com/moonkagariqaq/Lunagi/blob/prototype-i/Apache-2.0.txt)。参考程序依赖外部上游源码。兼容参数不能证明服务端身份。
