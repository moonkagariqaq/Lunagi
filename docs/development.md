# 开发与构建

主分支维护 4.0。界面使用 C# 和 WPF，后台由 Go 编写。服务随界面程序一起分发，用户无需单独安装 Go。

## Windows x64

准备 Go（版本见 [go.mod](../source/EsurfingGo/go.mod)）、Windows PowerShell 和带 WPF 的 .NET Framework 4.x。在仓库根目录执行：

```powershell
./source/Build.ps1
```

脚本先运行 Go 测试，再生成后台并嵌入 `build/Lunagi.exe`。不要单独运行后台文件。测试位于 [source/EsurfingGo](../source/EsurfingGo) 下的 `*_test.go` 文件中。

## 发布前检查

1. 在 Windows 上构建并运行 `build/Lunagi.exe --self-test`，检查退出码。此项需要可用的物理网卡。
2. 使用 `./source/Build.ps1 -Preview` 编译演示版，创建预览目录后运行 `build/Preview.exe --preview 目录绝对路径`。检查截图和 smoke.txt，勿分发演示版。
3. 在独立测试环境验证首次安装、升级、开机连接、断线恢复和移除。自动测试不能代替真实网络验证。
4. 运行 [打包脚本](../scripts/package.ps1)，检查安全软件结果和 SHA-256，再人工发布。

## 来源

认证核心基于 [EsurfingGo](https://github.com/xxmod/EsurfingGo)，部分实现参考 [ESurfingClient-CVersion](https://github.com/BadGhost520/ESurfingClient-CVersion)。详见 [NOTICE.txt](../NOTICE.txt) 与 [第三方许可证](../licenses)。第三方代码沿用原许可，本项目新增代码未单独指定开源许可。

[Beta 1 源码](https://github.com/moonkagariqaq/Lunagi/tree/v4.0.0-beta.1/research/2026-12-17/lean3/source) · [旧版工具与测试](https://github.com/moonkagariqaq/Lunagi/tree/257a6d6b653c60a3ac048650ccb89e49eb4b2e91) · [研发方向](../ROADMAP.md)
