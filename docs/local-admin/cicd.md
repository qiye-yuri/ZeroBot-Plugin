# aibot 从提交到回滚

这条流水线给 ZeroBot-Plugin 构建 Linux amd64 候选版。它在 GitHub 临时主机上启动真实程序，用合成 OneBot 检查私聊帮助，演练故障恢复后销毁环境。日常 Windows 机器人和真实 QQ 连接保持独立。

## 第一次看运行结果

打开 [Actions 运行列表](https://github.com/qiye-yuri/ZeroBot-Plugin/actions)，选择 **aibot CI/CD** 的一次 **push** 运行。先对照提交号，再按从左到右的顺序点开任务。工作流定义在 [aibot.yml](../../.github/workflows/aibot.yml)。

| 任务 | 做了什么 | 怎样判断成功 |
| --- | --- | --- |
| Test and build on Linux | 校验依赖、生成内嵌源码、跑内部测试、静态检查、编译和容器测试 | 测试无失败，后台会话返回 200，未登录访问概览返回 401，模拟私聊收到帮助 |
| Publish tested image to GHCR | 载入上一步保存的镜像，核对镜像 ID，以提交号标记并推送 | 在 Summary 看见标签和以 `@sha256:` 开头的摘要部分 |
| Deploy, reject a bad image and roll back | 换一台临时 Linux 主机，按摘要拉取镜像，部署、备份、注入故障并恢复 | 日志末尾出现 `PASS rollback`，恢复前后都收到正确帮助 |

`pull_request` 指向 `master` 时只做第一项。后两项显示跳过是正常现象。只有在 `qiye-yuri/ZeroBot-Plugin` 向 `codex/aibot-cicd` 或 `master` 的推送才会发布并演练。发布任务独有 `packages: write` 权限。拉取任务只读，两个任务都用 GitHub 临时签发的令牌，无需把个人访问令牌写进仓库。

### 如何看原有的 PR Check

同一个 PR 还会触发原有的跨平台检查。它使用 [共享检查流程](../../.github/workflows/lib_lint.yml) 和 [v2 规则](../../.golangci.yml)。先在日志列出全仓告警，把各规则的数量写入 Summary，再从共同祖先开始检查改动行。已有告警会出现在全量报告中，新增违规会阻断 PR。工具执行失败同样阻断。不要把改动行通过理解为仓库已经没有告警。

本地装好 golangci-lint 2.16.0 后，可运行 `go generate main.go`，再执行 `golangci-lint run --new-from-rev=origin/master --fix=false`。独立执行 `golangci-lint run --fix=false` 可以查看全量问题。

## 在 Windows 上练一次

需要有仓库写权限以及 Git 推送工作流文件的权限。在独立的开发副本中运行，先确认第一条命令输出 `codex/aibot-cicd`，第二条指向自己的仓库。每一次推送到这个分支都会尝试发布候选镜像。

```powershell
git branch --show-current
git remote get-url origin
git status --short
```

例如只改本文的一行说明，再仅提交这一个文件。不要把运行目录、用户凭据或日常配置加入 Git。

```powershell
git add -- docs/local-admin/cicd.md
git diff --cached --stat
git diff --cached --check
git commit -m "docs: 记录第一次 CI/CD 演练"
git push -u origin codex/aibot-cicd
git rev-parse HEAD
```

到 Actions 查找刚才的提交号。PR 打开后还会有一次合并候选的只读检查。PR 的测试合并提交号可能与推送提交号不同。工作流不会合并 PR，也不会更新生产环境。

## 理解构建和镜像

- [构建脚本](../../scripts/ci-linux.sh) 从 `go.mod` 使用项目指定的 Go 版本。`go generate main.go` 生成插件优先级需要的内嵌文件。`go test ./internal/...` 覆盖当前平台可用的内部包。第三方服务、付费模型和需要真实账号的测试不在本流程里。
- [资源脚本](../../deploy/linux/assets.sh) 从 Git 记录的 `data` 子模块提交只下载 [清单](../../deploy/linux/assets.sha256) 中的 7 个启动资源。用原始字节校验，不能用转换了换行符的工作区文件替换。更新子模块时同步复核清单。
- [Dockerfile](../../deploy/linux/Dockerfile) 使用锁定摘要的 Node 24 Debian 精简镜像。即使关闭 CGO，当前程序的动态加载依赖仍需要 glibc。构建上下文只放 Linux 程序和 LICENSE。程序已内嵌后台页面。图片、字体、插件数据、配置和数据库均不从本地打包。容器需要预先准备的工作目录，不能只拉一个镜像就连接 QQ。
- `sha-<完整提交号>` 便于从版本找到代码。实际部署使用 `ghcr.io/qiye-yuri/zerobot-plugin@sha256:<64位摘要>`。流水线还检查镜像 ID 和源码提交标签，发布时不重新编译。

## 在独立 Linux 环境复现

使用全新的代码副本、普通用户、Docker Engine 和支持 `up --wait` 的 Compose 插件。准备 Bash、Git、curl、GNU coreutils、diff 和可用的外网下载环境。容器本身禁用外网。检查 [Compose 配置](../../deploy/linux/compose.yaml) 和 [演练脚本](../../deploy/linux/rehearse.sh) 后，在仓库根目录执行。

若镜像是私有的，先用具有该包读取权限的账号执行 `docker login ghcr.io -u 你的用户名`，在密码提示中输入只含必要读取权限的凭据。不要把令牌贴进命令行或日志。详见 [GitHub 容器仓库说明](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry)。

```bash
# 打开一次成功的 push 运行，复制 Summary 中含完整摘要的镜像引用
read -r -p '镜像引用 ' ref
docker pull "$ref"
bash deploy/linux/rehearse.sh "$ref" rollback
```

仅验证启动时把 `rollback` 换成 `smoke`。要从源码重新生成本地镜像，可在装有对应 Go 版本的全新 Linux amd64 副本中运行以下命令。脚本会创建测试数据目录，若同名目录已存在会停止，请使用新的工作副本。

```bash
build_dir=$(mktemp -d)
bash scripts/ci-linux.sh "$build_dir"
docker build -f deploy/linux/Dockerfile -t aibot:local "$build_dir/image"
bash deploy/linux/rehearse.sh aibot:local rollback "$build_dir/assets"
```

## 故障和回退

1. 在每次演练专用的目录里写入[合成配置](../../deploy/linux/lab.json)，只在容器回环地址启动管理后台和反向 WebSocket。端口不映射到宿主机。
2. Compose 等待健康检查通过。[探针](../../deploy/linux/probe.mjs) 验证未登录访问边界，再发送 `/help`，检查回复对象和帮助正文。不会向真实 QQ 发送消息。
3. 停止机器人，复制完整工作目录，包括配置和 SQLite 文件。启动只在演练主机上构建的故障镜像。进程继续运行并改写标记，但管理后台没有响应。
4. 只有容器真的变为 `unhealthy` 且标记被改写，脚本才接受这次故障。随后恢复停机快照，比较目录内容，按原镜像重启，再次检查镜像 ID、健康状态、标记、配置和帮助回复。任何一步异常都会让任务失败。
5. 退出时回收本次 Compose 环境和临时数据。快照只用于演练。常驻服务的备份和回退仍按[运行维护](operations.md)执行。

排错时先找第一个失败的步骤。资源校验失败先比对子模块版本和文件字节。发布拒绝时核对包关联的仓库和写权限。故障镜像触发的一次 `unhealthy` 属于预期，必须再看到恢复通过。只有 CI 通过时，不能据此判断镜像已推送、回滚成功或 QQ 已收件。
