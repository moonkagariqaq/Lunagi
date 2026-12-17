# Lunagi Single · Go 后台

请从源码包根目录的 README.md 开始。Windows 入口是外层 WPF 的 Lunagi.exe，服务程序只由界面或系统服务管理器启动。旧版独立终端登录参数不适用于此候选。

Go 部分使用 go.mod 和 go.sum 固定依赖。在 Linux 可执行 `go test -race -mod=readonly ./...` 进行隔离验证。单独交叉构建服务可用 `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -o lunagi-service.exe .`；完整产品由上级目录的 Build.ps1 打包。协议代码继承自用户提交的 RC16，并未改用其他来源的发行二进制。
