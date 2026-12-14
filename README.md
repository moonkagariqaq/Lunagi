当前差异修订见 [Differential.md](Differential.md)，下方 18 项为上一版本记录。本版仅执行 9 项差异验证。

# Moonlight Prototype I · 双层 AES 互操作版

独立 Windows x64 控制台程序，系统 .NET Framework 4.8。尚未接入产品。仅作离线和本机模拟实验，不要填写真实凭据。History-abc3fe8.md 和 Dot 的 HANDOFF.md 是先前记录，本版变更以下文为准。

## 算法证据

- 使用 NIST SP 800-38A 附录 F.2.1、F.2.2 的四块 AES-128-CBC 标准向量验证单层双向运算。标准向量不覆盖天翼的封装。
- 使用本地 BadGhost520/ESurfingClient-CVersion 固定提交 5a60652b1cc75856582f1ed184b1c56d1e183a9b 中 CipherFactory.c 的映射。旧配置 CAFBCBAD-B6E7-4CAB-8A67-14D39F00CE1E 对应 aes_cbc.c。新增 Windows 配置 0E045477-EF58-46D8-BEE5-8D9D577C91F3 对应 aes_double_cbc.c。只取该配置公开参数，未复制其算法实现。原有常量保留 MIT 许可，新常量来自 KeyData.c，按 Apache-2.0 标注。二者均不构成服务器身份证明。
- tests/vectors.tsv 是用 tests/reference.c 在上述公开 C 源码上生成的独立参考值，并非运营方发布的协议向量。第一列 0 是旧配置，1 是 Windows 配置。每组 1、15、16、17 字节和两段 XML，含 UTF-8 边界。C 先自身解密核对，再由 C# 双向验证。Windows 组还用 OpenSSL 独立比对加密。
- 仅接受明确标识。票据阶段收到 Error-Code 200 可按新标识重新加密一次，沿用 Client-ID；不尝试未声明的算法，不重放登录。未执行服务器模块。

## 身份边界

合入 Dot 的 TrustPolicy.cs。门户可单独设置，但取票、登录、心跳、注销都锁定同一受信 HTTPS 源。继续检查 Windows 证书链及主机名；可选外部叶证书指纹只能进一步限制，不能替代正常链验证。未从门户学习指纹。前版的标准输入 JSON 及 --inspect-portal 离线检查见 History-abc3fe8.md。

## 本地复现

在此目录用 PowerShell 运行 ./Build.ps1、./tests/Vectors.ps1、python tests/test.py。前两个只需系统编译器。最后一项需要 Python 和 OpenSSL，临时测试证书限本机环回。18 个场景中 4 个由成品运行，其余使用同一核心加测试专用入口。tests/cloud 保留 Dot 原测试，不依赖它构建产品。

重新生成向量时，将 tests/reference.c 放在上述固定版本的 esurfingclient/app 目录，从该目录执行以下命令，用 Python 保留 UTF-8。运行时不需要 C 环境。

    gcc -Iinclude reference.c src/cipher/KeyData.c src/cipher/CipherUtils.c src/cipher/algo/aes_cbc.c src/cipher/algo/aes_common.c src/cipher/algo/aes_double_cbc.c -o ref.exe
    python -c "import subprocess,pathlib; pathlib.Path('vectors.tsv').write_bytes(subprocess.check_output(['./ref.exe']))"

## 真实联网门槛

此前 HTTP 7001 观测到的 DF4FF2CD-3387-4377-9A91-E90E05081073 没有可核对的算法映射及独立样例。拒绝测试仅重建其头部，未保留真实容器。需要该算法的权威参数与脱敏已知答案，或可信端点实际协商到已验证配置。另需独立可信的运营方 HTTPS 入口和有效证书，或可验证的官方服务身份协议及信任根。任一条件不足都不能据此提交凭据。本轮没有外网认证。
