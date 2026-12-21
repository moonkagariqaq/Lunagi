# Lunagi · Windows 后台

服务由月澜或 Windows 服务管理器启动。请从仓库根目录构建完整客户端，参见[开发与构建](../../docs/development.md)。

本目录使用 Go 模块固定依赖。运行 `go test -mod=readonly ./...` 进行测试。Linux 环境可运行 `go test -race -mod=readonly ./...` 检查并发访问。
