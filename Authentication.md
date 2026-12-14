# 本轮认证兼容性

现场仅对历史默认 HTTP 入口做一次无凭据 GET 和一次同源零算法协商。未带账号、密码、票据、MAC 或真实客户端标识。票据 URL 只有 wlanacip。协商 HTTP 200、Error-Code 200，23010 字节，前三字节 30 30 31，字段长度 64、36，ID 为 0A4E0BB5-A13D-4FB1-A5C5-D78F1D92CE64。未保留或执行模块。与上次 DF4FF2CD 不同，不能推定按次轮换或认证对端身份。

ESurfingClient-CVersion 5a60652b1cc75856582f1ed184b1c56d1e183a9b 的 app/src/cipher/CipherFactory.c 225–230 明确将此 ID 映射到 tea_triple_ecb，KeyData.c 369 提供公开参数（Apache-2.0）。C# 用统一半轮序列实现正逆变换。旧 Go 4c9f0b1 的 windows_zsm.go 有动态候选，本次只实现确定映射，不加载服务端模块。DF4FF2CD 仍无独立映射。

第五阶段 network/connectivity.go 和 network/client.go 读取并传递 CDC 路由头。新实现仅允许已信任 HTTPS 门户内的同源 GET 跳转。现场本次入口没返回 CDC 头，不能断定它是当地登录的必要条件。

官方 13.raw 的集群是 HTTP 发现线索。SelfDebugDll.dll 中 0x6718 调用 WinHttpSetOption 的选项为 0x58，按本机 winhttp.h 为 WINHTTP_OPTION_REDIRECT_POLICY，只涉及跳转。服务及桥接 DLL 的导入未给出生产验证链。不能排除内置模块有独立验证。需要运营方确认该校支持的认证服务名、认证方式或可验证签名规范。生产路径未启用 HTTP 登录。

## 复现

在上述 C 参考项目 app 目录放入本包 tests/TeaOracle.c，使用 Windows MinGW GCC 执行以下命令，将结果复制至本包根目录，仅供本地测试。

    gcc -O2 -Iinclude TeaOracle.c src/cipher/KeyData.c src/cipher/CipherUtils.c src/cipher/algo/tea_triple_ecb.c -o TeaOracle.exe

在本包根目录执行以下命令。测试需要 Python 和 OpenSSL。临时证书仅限测试进程回环。

    ./Build.ps1
    ./migration/Build.ps1
    python tests/test.py --tea
    python tests/test.py --route

结果为 tea 5 次 POST、teaUpdate 6 次 POST，均完成模拟注销。前者初始协商命中新算法，后者在取票更新时切换。C 端实际解密 C# 请求并生成加密响应。route 完成 5 次 POST，routeForeign 在 POST 前拒绝跨源门户跳转。没有真实取票或登录。
