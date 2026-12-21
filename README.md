<p align="center"><img src="source/Mark.png" width="92" alt="Lunagi"></p>

# Lunagi · 月澜

## [下载 Lunagi 4.0 Beta 1 · Windows 64 位（ZIP）](https://github.com/moonkagariqaq/Lunagi/releases/download/v4.0.0-beta.1/Lunagi-4.0.0-beta.1-windows-x64.zip)

五邑大学天翼校园 · 电脑直连网线 · 非官方客户端

解压后运行 **Lunagi.exe**，按提示安装后台服务。输入自己的校园网账号和密码，点击连接。需要开机自动联网时，在个人电脑上开启「记住密码」和「开机自动连接」。

[发布说明与文件校验](https://github.com/moonkagariqaq/Lunagi/releases/tag/v4.0.0-beta.1) · [反馈问题](https://github.com/moonkagariqaq/Lunagi/issues) · [4.0 对应源码](https://github.com/moonkagariqaq/Lunagi/tree/v4.0.0-beta.1/research/2026-12-17/lean3/source)

当前为公开测试版，路由器模式及长期运行仍在验证。程序未签名。如安全软件报警，请停止运行，勿关闭防护。

> **旧版提醒** · 3.1.1 的 Defender 检测尚未解除，请勿下载安装旧版。

<details>
<summary>3.1 系列历史文档与研发记录（不适用于 4.0）</summary>

## 研发状态 · 2026-12-14

Moonlight I–V 逐步改进会话调度、故障恢复和重定向保护。VI 已冻结。Research 的现场观测确认断网恢复后仍需手动登录。

**新 C# 核心尚未通过真实认证验收。** 独立的 [Prototype I](https://github.com/moonkagariqaq/Lunagi/tree/prototype-i) 已推进至 [migration-prep](https://github.com/moonkagariqaq/Lunagi/tree/migration-prep) 的 `fd899f9`，增加网卡、DNS 与门户地址适配。产品仍使用原有核心。

[按提交查看研发历史与实验数据](CHANGELOG.md) · [查看发布阻断与验收条件](ROADMAP.md)


**安静地，保持连接。**  Windows 校园网连接助手，原名 CampusLink。3.1 初月（First Moon）适配广东天翼校园的部分网络环境，非官方客户端。未验证其他学校，暂不支持需要短信验证码的流程。

| 晨汐 | 月澜 | 暮樱 |
| :---: | :---: | :---: |
| ![晨汐](docs/tide.png) | ![月澜](docs/moon.png) | ![暮樱](docs/sunset.png) |

截图使用模拟账号。首次使用默认月澜，升级沿用原有外观偏好。

> [!IMPORTANT]
> 仅使用本人获准使用的账号，请遵守学校与运营商规定。公共电脑请勿记住密码。开机后台可在登录前联网，安装时会调整原客户端服务。反馈问题前请遮挡账号、网络地址和日志中的个人信息。
>
> [使用声明](DISCLAIMER.md) · [隐私与数据清理](PRIVACY.md)

## 快速开始

1. 旧版已暂停推荐，请使用页面顶部的 4.0 下载入口。
2. 解压运行 Lunagi.exe，输入自己的校园账号和密码，点连接。程序未签名，请核对来源与 SHA256SUMS.txt。
3. 通常保留智能自动即可。需要指定网卡、电脑直连或路由器时，打开设置中的网络连接。

点击首页的脱敏账号可以修改登录信息。等待重连时可立即重试或查看诊断。设置中的背景与外观可切换主题、调整模糊、拖动和缩放本地壁纸。自选图片副本保存在 %LOCALAPPDATA%\CampusLink\Wallpapers。

## 从 CampusLink 升级

先退出旧版托盘界面，保留已安装的 CampusLinkAuto 服务。3.1.1 兼容旧的 2.1.0 后台接口。若要让后台也使用精简日志后的认证核心，请在已在线、已开启自动连接时手动更新后台。更早的后台可能需要在「设置 → 关于 Lunagi → 后台服务」手动更新，期间可能短暂断网。请保留旧版并在本机操作。关闭记忆账号会同时关闭开机自动连接。密码由 Windows DPAPI 加密保存。

## 来源与致谢

本项目没有从零重新实现全部认证协议，明确使用和修改了以下项目：

| 来源 | 使用方式 | 授权 |
| --- | --- | --- |
| [xxmod/EsurfingGo](https://github.com/xxmod/EsurfingGo) | 认证核心基础；基于提交 `c25e908755ddd56acf51698eee2cb9e19b44029d` 修改 | MIT |
| [BadGhost520/ESurfingClient-CVersion](https://github.com/BadGhost520/ESurfingClient-CVersion) | 参考并改写 `src/cipher/algo/windows/win_zsm.c` 的 Windows ZSM 数据解析，移植到 Go | Apache-2.0 |
| [emmansun/gmsm](https://github.com/emmansun/gmsm) | 密码算法依赖 | MIT |
| [google/uuid](https://github.com/google/uuid) | UUID 依赖 | BSD-3-Clause |
| [ulikunitz/xz](https://github.com/ulikunitz/xz) | LZMA 解压依赖 | BSD-3-Clause |

本次新增和改动主要包括：物理网卡与出口绑定、Windows 原生算法兼容、票据协商、心跳响应兼容、敏感日志抑制、简化界面、DPAPI 设置存储，以及独立 Windows 服务。下载的 Windows 认证模块仅作为数据解析，不作为本地程序加载执行。

详细来源、保留的版权说明和变更说明见 [NOTICE.txt](NOTICE.txt)，第三方许可证全文见 [licenses](licenses)。新增代码尚未单独指定开源许可证；第三方代码仍受其原有许可证约束。

## 目录

```text
source/Mobile.cs               WPF 界面与主题
source/CampusLink.cs           启动、设置、服务及认证进程管理
source/EsurfingGo/             修改后的 Go 认证核心
source/Build.ps1               Windows 构建脚本
extras/CampusHotspotLogon.cs   可选的登录后自动热点工具
licenses/                     第三方许可证
NOTICE.txt                    来源与修改说明
```

## 构建

需要 Windows、Go 1.25 或更新版本，以及 Windows 自带的 .NET Framework C# 编译器。安装 Go 并添加到 PATH 后运行：

```powershell
./source/Build.ps1
```

脚本先运行认证主包、network 和 utils 的测试，再编译核心与界面。生成的 `Lunagi.exe` 内嵌认证模块，独立 `campus-core.exe` 主要用于开发。

完整 cipher 测试曾在开发机器上受到安全软件阻止，因此这里不声称完整测试套件全部通过。不需要关闭安全防护来使用本项目。

## 使用

打开 `Lunagi.exe`，输入自己的账号密码，选择是否记忆和自动连接。首次安装开机后台需确认 Windows 管理员提示。后台服务使用 `LocalService` 账户，程序位于 `%ProgramData%\CampusLink\bin`，加密设置位于 `%ProgramData%\CampusLink\data`。

安装后台会停止原天翼客户端并将其服务改为手动启动，避免两个客户端同时认证。高级设置可以移除 CampusLink 后台并恢复原服务此前的启动类型。关闭窗口只隐藏界面；要停止当前连接，点击首页电源按钮。仍启用自动连接时，下次启动系统会重新连接。

## 热点和 Clash

可选热点工具独立于校园认证服务，见 [extras/README.md](extras/README.md)。它不会修改热点名称、密码、Clash 配置或防火墙。

Windows 热点共享和 TUN 可能存在转发/路由冲突，不能仅通过更换认证客户端解决全部情况。本机采用国内 IP 绕过 TUN、代理节点和校园认证地址排除等配置验证了电脑与手机同时联网。具体网段、节点、规则版本均因环境而异，仓库不包含本机订阅或私有配置，不能直接照抄固定地址作为通用方案。

## 隐私与限制

仓库不包含实际校园账号密码、DPAPI 配置、订阅链接、Clash 密钥或运行日志。请勿将 `%ProgramData%\CampusLink\data`、个人 `.env` 或本地日志上传到 GitHub。

DPAPI 加密不是对本机管理员的绝对隔离。请仅在自己的 Windows 账户和授权网络上使用。网络认证逻辑仍依赖校园服务器，账号失效、服务器变更或需要短信验证时，需要另行适配。


## 美术与协作

内置照片来源和许可见 NOTICE.txt。Made with ♡ by moonkagariqaq & Codex.

<details>
<summary>🌌 宇宙级免责声明（彩蛋）</summary>

宿舍断电、校园网欠费、水星逆行或宇宙热寂时，月澜也可能掉线。

如果连接后出现高数挂科、早八迟到、室友脱单或排位连跪，请谨慎建立因果关系。

**本项目唯一希望保持连接的是你的校园网，至于你和她之间的连接，恕本软件暂不支持。**

🌙 *Quietly connected.*

</details>


</details>
