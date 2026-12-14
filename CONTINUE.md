# 云端接续入口

研发基线 e253dc45b4fbc24badac144b7a1bc81b5cff6d10。此分支与产品历史独立，未替换正式核心。源码和构建方法见 Authentication.md、migration/Contract.md。C 参考依赖仅用于离线互操作，生产构建不依赖它。

## 脱敏现场结论

广东校园有线环境，旧服务停用，默认外网由另一接口维持。有线绑定的 HTTP 请求被重定向至运营商客户端引导页，外网 HTTPS 超时。此时门户提供了 wlanuserip、wlanacip 两个字段，票据和登录均指向同一 HTTP 7001 服务。未保存参数值。适配器输出 status、error，退出 1，未进入取票。另一次仅对该服务执行标准 TLS 握手，TCP 成功，TLS 返回 WRONG_VERSION_NUMBER，未取得证书。未提交真实账号、未取得票据、未登录。不能把另一接口联网或模拟通过视作成功。

## 接续重点

migration/NetworkPath.cs 的 Entry 首先调用 TrustPolicy.Target。Session.Discover 和 BindAuthentication 仍会检查端点。HTTPS、显式授权来源、同源约束是原型设计，未经确认是运营商要求。旧 Go 允许 HTTP，业务加密与校验和不能证明对端身份。官方样本表明服务与 UI 使用内部管道，未证实有受支持的无人值守接口。优先确认运营方的可信入口、可验证服务签名或官方委托登录方式。勿用现场地址自动授信。

## 仅当需要复现旧宿主时

phase5-reference.patch 仅含相对产品快照的三个宿主源码和两个 Go 对照文件差异。以下 PowerShell 在研发分支根目录运行，生成临时独立参考仓库，不改产品。宿主脚本硬编码了旧提交，临时副本仅替换引用。主线资源直接复用，未打包官方客户端。

    $ref=Join-Path $env:TEMP ([guid]::NewGuid().ToString())
    git clone --no-checkout https://github.com/moonkagariqaq/Lunagi.git $ref
    git -C $ref checkout --detach 9c96ee65924fa5961702d3e05a2bd42fceffa3fe
    git -C $ref apply --index (Resolve-Path ./phase5-reference.patch).Path
    git -C $ref -c user.name=Local -c user.email=local@localhost commit -m reference
    $sha=git -C $ref rev-parse HEAD
    (Get-Content migration/Test.ps1 -Raw).Replace('4c9f0b1c1ffcd030ab23cc4793093c4125eef1d3',$sha) | Set-Content migration/LocalHost.ps1 -Encoding UTF8
    ./migration/LocalHost.ps1 -Phase5Repo $ref
