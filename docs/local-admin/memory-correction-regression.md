# 个人偏好更正回归

2026-12-29 在独立目录完成自动化复验。本次只补测试，机器人行为、配置和权限均未变。保存与召回规则见[分层记忆与滚动摘要](layered-memory.md)。

## 合并与复验

[PR #75](https://github.com/qiye-yuri/ZeroBot-Plugin/pull/75) 于 2026-12-29 合入 `master`。[合并提交 `a863e368`](https://github.com/qiye-yuri/ZeroBot-Plugin/commit/a863e3680260a82223e942195d72b3f6fe7a68f4) 的父提交依次为 `af182558` 和 `1a40164a`，完整文件树与送审版本一致。

合入前从送审提交重新生成隔离副本，复跑下文所列的 272 项顶层测试、三个模块的静态检查、两条重点用例、七种模拟错误及三轮跨批次检查，结果均符合预期。GitHub 未返回 CI 检查项。改动仅涉及测试和说明，日常服务未变。

## 回归用例

- `TestLayeredPersonalRevisionIsolationAndSharedKnowledge` 用两条独立消息把红茶改成绿茶。更正沿用原编号，版本升至 2，来源指向更正消息。缺少版本或沿用旧版本的写入会被拒绝。Agent 只读到绿茶，管理接口仍能查到第 1 版及其原始来源。
- `TestRecommendationReceivesCorrectedPreference` 先保存恐怖游戏偏好，再改成不含恐怖元素的解谜游戏，最后请求推荐。发给本地模拟模型的请求按顺序保留两次表述和推荐问题。宿主在历史之后只附加一次新偏好，旧偏好不再作为记忆附加。模拟模型返回结束动作，全程只有一次请求。

## 复验方法与结果

从仓库根目录执行下列命令。使用独立数据目录，按项目测试要求准备固定图片、字体和词典等资源。Agent 子模块锁定的模型库版本与根模块不同，需在子模块下运行自身测试。直接从根模块运行 Agent 自测会因 `NewOpenAI` 参数数量不同而编译失败。

```sh
go -C third_party/zbputils test -count=1 -skip '^TestReal' ./chat
go -C third_party/go-onebot-agent test -count=1 -skip '^TestReal' ./...
go test -count=1 -skip '^TestReal' ./plugin/aichat
go test -count=10 -shuffle=on -run '^(TestRecommendationReceivesCorrectedPreference|TestLayeredPersonalRevisionIsolationAndSharedKnowledge)$' github.com/FloatTech/zbputils/chat
```

聊天组件 170 项、Agent 29 项、AI 聊天插件 73 项顶层测试通过，各自的 `go vet` 均通过。两条重点用例各重复 10 次通过。

另在隔离副本中逐项模拟七种错误，均触发对应断言。错误包括来源未更新、更正消息丢失、记忆混入固定提示、重复召回、召回旧偏好、Agent 可读旧版、管理接口丢失旧版。用两个独立测试批次连续更正同一属性，再发起普通请求，3 轮均未出现跨批次或回流到普通会话的情况。

测试直接保存结构化记忆并检查请求内容，未验证真实模型能否从自然语言提取更正或给出合适推荐。未连接真实 QQ，未部署或重启日常服务。
