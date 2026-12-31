2026-10-31交付完成：[PR #68](https://github.com/qiye-yuri/ZeroBot-Plugin/pull/68)已上传、审查并合入master，合并`39742d34`，锁定头`9161aeda`，合并树完全一致。实现`d86119f6`对应15:35已部署候选；相关回归、7次假模型专项和153项完整隔离通过，GitHub无CI检查项，不记CI通过。说明与交付记录同步，未重复部署，已取消QQ验收不重排、不记实机通过。

2026-10-31必要修复：[凭据设置消息脱敏](credential-history.md)，补齐画图密钥、B站Cookie及旧历史回放/摘要路径，保留测试隔离元数据。基线master c3660663；验证、部署及交付状态见[本批记录](credential-history-acceptance.md)。不扩展后台网页，已取消QQ验收不重排、不记实机通过。

2026-10-31收尾：FTB首次文件发送状态修复已通过审查并合入[PR #67](https://github.com/qiye-yuri/ZeroBot-Plugin/pull/67)，合并2c93aabf，审查头c0236ac0，文件树完全一致。产品源码与12:02已部署候选一致，无需再次部署；已取消QQ验收不重排、不记实机通过。

2026-10-31 12:02：FTB首次发送状态修复完成核心/后台回归、阻塞回执专项、重发/取消/测试隔离复验、最终153项完整隔离及备份部署。发送回执返回前保持busy，重复操作和配置保存被拒；配置/下载次数/OneBot/监控保持。用法见[说明](ctb-delivery-lifecycle.md)，证据见[本批记录](ctb-delivery-lifecycle-acceptance.md)。已取消QQ验收不重排，无新后台页面。

2026-10-31新候选：[FTB首次发送保持忙碌](ctb-delivery-lifecycle.md)。核对当前代码并复现下载结束到QQ回执间过早释放状态，复用原锁修复连续阶段，保留发送独立超时、文件与已扣次数。验证见[本批记录](ctb-delivery-lifecycle-acceptance.md)。基于收尾PR #66后的最新master，不新增后台页面、不重排已取消QQ验收。

2026-10-31前批收尾：按现行开发交付顺序，PR #66已审查并合入master（72ac2863），合并树与锁定头6a8694a4完全一致。代理/TLS复验通过，原完整隔离及部署哈希对应已核对；没有重启服务或重新安排QQ验收。此后新目标以更新后的master为基线。

2026-10-31 11:06：B站查询环境代理修复已完成回归、25项B站隔离、最终153项完整隔离及备份部署。仅接入标准进程代理，配置/Cookie/OneBot/监控保持，未改代理值或新增网页。用法见[说明](bili-query-proxy.md)，验证与限制见[本批记录](bili-query-proxy-acceptance.md)。已取消QQ验收不重排，不将历史实网失败标为通过。

2026-10-31新候选：[B站查询遵循进程代理](bili-query-proxy.md)。核对待办后复现共用客户端忽略环境代理，最小修复接入Go标准代理选择；保留超时、TLS和原重试规则。目标与证据见[本批记录](bili-query-proxy-acceptance.md)。已取消QQ验收不重排，不新增后台页面，未将历史接口失败标为已解决。

2026-10-31合入更新：按用户明确要求，PR #60～#65已审查并依赖顺序合入master，各合并树与审查头一致，产品源码与已部署候选一致；本次未重启服务。剩余QQ验收仍为用户取消，不记实机通过、不再要求配合。审查、复验与提交详情见[六项PR合入记录](pr60-65-review-merge.md)。下方草稿/未合入表述保留对应历史阶段。

2026-10-30用户更新：用户明确“剩下的不用验收”，本轮五项剩余QQ配合验收已取消，不再请求测试或反馈；验收队列关闭为0/5。此状态是用户取消，不是实机通过，已有自动化/隔离/部署证据及公共接口未成功的限制保留。当前PR #60～#65仍为草稿、未合入。下方旧队列与待配合文字为历史记录，以本条为准。

2026-10-30 20:54：查弹幕头像故障降级完成合成头像/整页渲染、B站回归、最终153项完整隔离及备份部署，配置/Cookie/OneBot/监控保持。QQ队列现5/5，进入[集中验收清单](qq-batch-20261030.md)，未验收不合入；真实公共样本本次请求失败/超时，未记出图通过。用法见[头像降级](danmaku-avatar.md)，证据范围见[本批记录](danmaku-avatar-acceptance.md)。

2026-10-30第五项候选为[查弹幕头像故障降级](danmaku-avatar.md)：可选头像失败不丢失记录、不串图，共享3秒等待。合成整页渲染通过；公共样本本次在记录接口超时，出图未验证。开发与部署见[本批记录](danmaku-avatar-acceptance.md)，完成后按[五项清单](qq-batch-20261030.md)统一配合，未验收不合入。

2026-10-30 20:05：FTB运行中任务取消完成开发、Go回归、合成子进程/独立OneBot专项、最终153项完整隔离及备份部署。1,370份备份核对，原配置/下载次数/OneBot/监控保持，单实例和后台健康通过。QQ现4/5，满5项统一配合，未验收前不合入；非必要后台仍暂停。用法见[FTB取消](ctb-cancel.md)，结果见[验收记录](ctb-cancel-acceptance.md)。

2026-10-30下一必要目标为[FTB运行中任务取消](ctb-cancel.md)：补齐串行长查询/下载的主人停止入口，复用现有上下文和锁，保留文件及已扣次数，不新增后台页面。目标核对与验证见[本批记录](ctb-cancel-acceptance.md)；完成部署独立检查后登记第4项，此前QQ仍3/5，满5项统一配合，未验收不合入。

2026-10-30 19:45：已收敛此前部署但未上传的画图结构化错误回执，修复数值错误码精度损失；画图/配置回归、错误详情/脱敏/预算与前置功能专项、最终153项完整隔离及备份部署通过。配置、OneBot、监控及画图配置库/预算账本保持。详见[本批交付记录](image-error-delivery.md)。仍归画图第1项，QQ队列3/5，满5项统一配合；未合入master，非必要后台保持暂停。

2026-10-30本轮优先收敛[已部署画图错误详情](image-error-delivery.md)：源码尚未上传，审查另复现并修复数值错误码精度损失，补齐可复验的公开测试与使用说明。本项沿用画图第1项，QQ队列保持3/5，不拆分凑数；非必要后台暂停，未验收不合入。

2026-10-30 19:25：B站视频基础信息优先返回已完成开发、B站全包/慢响应/HTTP回归、5项公开样本独立机器人、25项原路由权限及最终153项完整隔离，并备份部署。OneBot、配置、Cookie与监控保持，单实例和后台健康通过。QQ当前3/5，满5项统一配合、未验收不合入；上游成功总结缺口仍保留。详见[用法](bili-video-first.md)和[验收记录](bili-video-first-acceptance.md)。

2026-10-30下一必要目标为[B站视频基础信息优先返回](bili-video-first.md)：现有可选总结会拖延已就绪的标题/封面，现拆分发送并限制总结HTTP等待。保留业务码-1和有效总结样本缺口，不新增后台页面。开发与验证见[本批记录](bili-video-first-acceptance.md)；部署独立检查完成后才登记第3项，继续满5项统一QQ配合、未验收不合入。

2026-10-30 17:53：FTB已下载文件重发完成开发、Go回归、合成下载器/独立OneBot专项、最终153项完整隔离及备份部署。1,369份备份核对，原配置/下载次数/OneBot/监控保持，单实例与后台健康通过。QQ队列现为2/5：画图批次1项、FTB重发1项；满5项统一配合，均未合入master。详见[使用说明](ctb-resend.md)和[本批验收](ctb-resend-acceptance.md)，非必要后台网页继续暂停。

2026-10-30下一必要功能确定为[FTB已下载文件重发](ctb-resend.md)：补齐原有“发送失败后联系主人重发”的命令缺口，不重新下载、不扣下载次数，不新增后台页面。目标核对、开发与验收见[本批记录](ctb-resend-acceptance.md)。上批画图继续待QQ；本批完成部署独立检查后按真实缺口登记，满5项统一配合，未验收不合入。

2026-10-30 17:35收敛交付：画图、引用图片与撤回候选已完成相关Go回归、十个专项、最终153项完整隔离和备份部署；最终帮助/选择/撤回、测试无回流及11项页面复验通过。1,369份备份核对，原配置/OneBot/监控保持、单实例与后台健康通过。详见[收敛验收记录](image-convergence-acceptance.md)。QQ仍为1/5，满5项统一配合，未合入master，非必要后台网页继续暂停。

2026-10-30收敛候选：画图、引用图片与撤回进入同一开发分支，补齐前N张参考图选择说明、统一候选程序复验入口和撤回读取/在途摘要回归。范围、结果及部署/上传状态见[本批验收记录](image-convergence-acceptance.md)。QQ队列仍为1/5，满5项统一配合；未合入master，非必要后台网页继续暂停。

2026-10-30现行安排：见[后续开发详细计划](post-20261030-development-plan.md)。先收敛已部署的画图、引用图片与撤回候选；暂停非必要后台网页开发，只保留阻断既有必要功能的明确故障修复。QQ配合当前1/5，上述画图补测沿用同一项，继续累计5项统一进行；历史完成项与本次文档不计数。下方日期化记录保留当时状态。

2026-10-29：PR #55～#59五项已完成集中真实非空验收、用户QQ收件确认并依次合入master，源码与已部署候选一致。详见[最终验收及合入记录](task-usage-batch-20261029.md)。QQ队列已清空为0/5，后续继续累计5项统一配合；下方保留历史登记过程。

2026-10-29最慢耗时排序已完成102项回归、最终150项隔离、01:06备份部署及实际空窗口/排序/刷新/重置/报告检查。本轮QQ队列已累计5/5，统一安排真实非空及收件验收，未提前合入；见[本批清单](task-slowest-sort-acceptance.md)。

2026-10-29最慢请求耗时排序：已实现，102项相关回归通过；操作见[使用说明](model-request-statistics.md#按窗口内最慢请求耗时排序)，部署及集中验收状态见[本批清单](task-slowest-sort-acceptance.md)。原值排序、未知末尾，QQ配合按实际缺口累计5项，未提前合入。

2026-10-29后续规划：下一项为[按窗口内最慢请求耗时排序](post-pr58-development-plan.md)，4个工作包、11项验收标准，预计4～6小时有效工时。仅规划，尚未实现；复用已有耗时，摘要显示最慢已知值和覆盖，原值排序、未知末尾，不新增采集或通用统计框架。QQ队列保持4/5，继续满5项统一配合。

2026-10-28单次请求耗时已完成99项回归、最终150项隔离、23:29备份部署及实际空窗口/口径/刷新/重置/报告检查。当前QQ队列4/5，真实非空继续满5项统一验收，未合入；见[本批清单](task-request-duration-acceptance.md)。

测试数据隔离、主人测试命令及历史提取要求见[测试数据隔离](test-data-isolation.md)。

分层记忆已部署；范围、操作及限制见[分层记忆与滚动摘要](layered-memory.md)，实际验证范围见[部署与实机验收](layered-memory-acceptance.md)。

2026-10-28任务明细单次请求耗时：已实现，99项相关回归通过；操作见[使用说明](model-request-statistics.md#任务明细显示单次请求耗时)，部署及验收状态见[本批清单](task-request-duration-acceptance.md)。复用已有字段，报告精度保持，QQ配合继续按实际缺口累计5项，未提前合入。

2026-10-28后续规划：下一项为[任务明细显示单次请求耗时](post-pr57-development-plan.md)，4个工作包、11项验收标准，预计3～5小时有效工时。仅规划，尚未实现；直接显示已有milliseconds，区分已知0和未知，不增加采集或通用格式框架。QQ队列保持3/5，继续满5项统一配合。

2026-10-28类别筛选已完成96项回归、最终150项隔离、22:53备份部署及实际空窗口/类别/刷新/重置/报告检查。当前QQ队列3/5，真实非空继续满5项统一验收，未合入；见[本批清单](task-kind-filter-acceptance.md)。

2026-10-28按请求类别筛选任务：已实现，96项相关回归通过；操作见[使用说明](model-request-statistics.md#按请求类别筛选任务)，部署与验收状态见[本批清单](task-kind-filter-acceptance.md)。保留完整组和报告，QQ配合继续按实际缺口累计5项，未提前合入。

2026-10-28后续规划：下一项为[按请求类别筛选任务](post-pr56-development-plan.md)，4个工作包、11项验收标准，预计4～6小时有效工时。仅规划，尚未实现；复用现有kind按组匹配，不增加后端或通用筛选框架。QQ队列保持2/5，继续满5项统一配合。

2026-10-28标识筛选已完成93项回归、最终150项隔离、21:36备份部署及实际空窗口/输入/刷新/清除/重置/报告检查。当前QQ队列2/5，真实非空继续满5项统一验收，未合入；见[本批清单](task-identity-filter-acceptance.md)。

2026-10-28按会话或任务标识筛选：已实现，93项相关回归通过；使用见[说明](model-request-statistics.md#按会话或任务标识筛选)，部署与验收状态见[本批清单](task-identity-filter-acceptance.md)。复用关联分组精确匹配，QQ配合继续按实际缺口累计5项，未提前合入。

2026-10-28后续规划：下一项为[按会话或任务标识筛选](post-pr55-development-plan.md)，4个工作包、11项验收标准，预计4～6小时有效工时。仅规划，尚未实现；复用有效关联分组做本地完整精确匹配，不加后端或持久化。QQ队列保持1/5，继续满5项统一配合。

2026-10-28任务用量汇总表已完成90项相关回归、最终150项隔离、21:00备份部署及实机空态/刷新/重置/报告检查。旧真实样本离线对照通过，新部署非空按实际缺口登记1/5，累计5项统一QQ配合，尚未合入。详见[本批清单](task-usage-table-acceptance.md)。

2026-10-28任务用量汇总表：已实现，90项相关回归及最终窄屏表格专项通过。入口和口径见[使用说明](model-request-statistics.md#任务用量汇总表展示)，部署及实际验收状态见[本批清单](task-usage-table-acceptance.md)。QQ配合按实际缺口累计到5项，不提前合入。

2026-10-28后续规划：下一项为[任务用量汇总表展示](post-pr54-development-plan.md)，含4个工作包、11项验收标准，预计4～6小时有效工时。仅设计，尚未实现；沿用现有四字段统计，改善匹配任务与全窗口对照。QQ队列保持0/5，后续按实际配合缺口累计5项统一验收。

2026-10-28晚：PR #50～#54五项已完成集中真实非空验收、用户QQ收件确认并依次合入master，前批重置回读和实机截图已补齐。详见[最终验收与合入记录](pr50-54-batch-acceptance.md)。QQ队列已清空为0/5，后续继续累计5项统一安排。

2026-10-28筛选结果已知输入与缓存用量小计：已实现，89项相关回归通过；操作见[使用说明](model-request-statistics.md#筛选结果已知输入与缓存用量小计)，最终部署与集中验收状态见[本批清单](task-token-summary-acceptance.md)。已完成备份部署及独立检查，当前5/5；空闲时段统一QQ配合，最终重置回读/实机截图集中补核对，未合入。

2026-10-28后续规划：下一项为[筛选结果已知输入与缓存用量小计](post-pr53-development-plan.md)，含4个工作包、11项验收标准，预计4～6小时有效工时。仅设计，尚未实现；现有功能与QQ队列4/5保持，完成第五项部署独立检查后再统一安排配合验收。

2026-10-28按输出用量已知情况筛选：已按[详细计划](post-pr52-development-plan.md)实现，86项相关回归、最终150项隔离及备份部署独立检查通过；操作见[使用说明](model-request-statistics.md#按输出用量已知情况筛选)，部署与集中验收状态见[本批清单](task-output-coverage-filter-acceptance.md)。当前队列4/5，真实非空与QQ配合继续满5项统一验收，尚未合入master。

上一批记录（2026-10-28筛选结果已知输出量小计）：已按[详细计划](post-pr51-development-plan.md)实现，83项相关回归、最终150项隔离及备份部署独立检查通过；操作见[使用说明](model-request-statistics.md#筛选结果已知输出量小计)，部署与集中验收状态见[本批清单](task-output-summary-acceptance.md)。当前队列3/5，真实非空及QQ配合继续满5项统一验收，尚未合入master。

上一批记录（2026-10-28请求关联类型筛选）：已按[详细计划](post-pr50-development-plan.md)实现，80项相关回归、最终150项隔离及备份部署独立检查通过，使用方式见[说明](model-request-statistics.md#按请求关联类型筛选)，部署及集中验收状态见[本批清单](task-association-filter-acceptance.md)。当前队列2/5，真实非空与QQ配合继续累计5项统一进行，尚未合入master。

上一批记录（2026-10-28输出量排序）：已实现[按窗口内已知输出量排序](model-request-statistics.md#按窗口内已知输出量排序)，77项相关离线回归通过，最终部署与上传进度见[验收清单](task-output-sort-acceptance.md)。本批已部署并通过独立检查，真实非空与QQ验收登记1/5，累计5项统一安排，尚未合入master。

此前规划基线（2026-10-28）：PR #46～#49已集中验收并合入master，QQ配合队列0/5。下一批规划为[按窗口内已知输出量排序](post-pr49-development-plan.md)，含4个工作包、10项验收标准，预计3～5小时有效工时；尚未实现，本轮文档不计入队列，继续累计5项统一验收。

# 本地机器人管理后台：使用与开发文档

PR #45任务摘要用量提示计数已完成开发、部署验收及合入，当前结果与证据边界见[最终清单](task-risk-counts-acceptance.md)。PR #44历史结果见[验收清单](task-view-layout-acceptance.md)。PR #43历史结果见[验收清单](task-outcome-summary-acceptance.md)。PR #42重置历史结果见[验收清单](task-view-reset-acceptance.md)。PR #41结果筛选历史记录见[验收清单](task-outcome-acceptance.md)。PR #40历史结果见[任务摘要验收](pr40-deployment-acceptance.md)。

历史交付（PR #45阶段）：代码已审查并合并至master：[PR #45](https://github.com/qiye-yuri/ZeroBot-Plugin/pull/45)，任务摘要用量提示计数已部署，非空后台、完整报告及用户QQ收件核对通过。使用方式与既有验收结果保持，合并记录见[GitHub交付](github-delivery.md)。

既有部署记录（2026-10-26）：资源只读检查、AI费用风险提示、分组用量、页面阈值和JSON报告导出已安装到日常实例。后台访问保护、静态资源一致性、单实例及QQ连接检查通过。真实Chrome后台扫描、异常筛选、资源报告下载、空用量显示、页面阈值应用/恢复及用量报告下载通过；QQ服务列表已由用户确认通过。非空用量已用用户空闲时段的真实请求核对通过，本轮未新增模型调用。下文标注“未部署”的日期化记录为当时状态。

管理本机ZeroBot-Plugin及已有OneBot连接。首次使用从[使用指南](user-guide.md)开始；日常配置、排障和历史验收按下列入口查找。

## 当前版本与计划

上一批设计见[PR46后详细开发计划](post-pr46-development-plan.md)：按窗口内请求次数降序排序，4个工作包、10项验收标准，预计3～5小时有效工时，本批已实现并通过72项回归，依赖PR #46；部署及集中验收状态见[排序清单](task-count-sort-acceptance.md)。

历史批次设计见[PR45后详细开发计划](post-pr45-development-plan.md)：包含任意用量提示的任务筛选。复用四类提示的并集，保留整组范围、结果交集及完整报告；4个工作包、10项验收标准，预计3～5小时有效工时，本批已实现，测试、部署和合入状态见[验收清单](task-any-risk-acceptance.md)。

本批设计见[PR44后详细开发计划](post-pr44-development-plan.md)：任务摘要用量提示计数。复用已有逐请求规则，展示四类可重叠计数，保留报告及阈值契约；4个工作包、11项验收标准，预计4～6小时有效工时，本批已通过68项回归、非空部署验收并合入，状态见[验收清单](task-risk-counts-acceptance.md)。

本批设计见[PR43后详细开发计划](post-pr43-development-plan.md)：任务视图排版与可读性。整理标签/选择框的自适应布局和摘要四段分行，保留原生控件、计算与报告；4个工作包、11项验收标准，预计4～6小时有效工时；本批已通过66项回归及非空部署验收并合入，状态见[排版验收](task-view-layout-acceptance.md)。

本批设计见[PR42后详细开发计划](post-pr42-development-plan.md)：任务摘要展示请求结果分布。复用组内outcome，固定显示接口完成、失败、提前关闭和未知计数，保留完整报告格式；4个工作包、11项验收标准，预计4～6小时有效工时，实现、相关65项回归、部署验收与合入已完成，最终状态见[本批清单](task-outcome-summary-acceptance.md)。

本批设计见[PR41后详细开发计划](post-pr41-development-plan.md)：一键重置任务视图，恢复风险、结果、排序并收起明细，保留已应用阈值、草稿与完整请求。4个工作包、11项验收标准，预计有效工时3～5小时；本批实现、63项相关回归、部署验收及合入已完成，最终状态见[验收清单](task-view-reset-acceptance.md)。

本批设计见[PR40后详细开发计划](post-pr40-development-plan.md)：按请求结果筛选任务。包含5个工作包、12项验收标准与任务级组合语义，实现、62项相关回归、部署验收及PR #41合入已完成；最终状态见[本批清单](task-outcome-acceptance.md)。复用现有数据与页面逻辑，不增加接口或存储。

本批设计见[PR39后详细开发计划](post-pr39-development-plan.md)：任务摘要与按需展开，包含5个顺序工作包、12项验收标准、刷新与焦点契约。已完成实现、部署验收及PR #40合入，使用见[任务摘要](model-request-statistics.md#任务摘要与按需展开)；部署与验收状态见开发进度，按开发、部署验收、合入、下一个目标推进。

后续开发见[PR37后详细计划](post-pr37-development-plan.md)：逐请求风险原因定位，包含5个工作包、10项验收标准及简洁实现约束。已完成逐请求风险原因的本地实现，使用见[逐请求风险原因](model-request-statistics.md#逐请求风险原因本地实现)；已通过PR #39合并至master并部署。

状态核对日期：2026-10-26（Asia/Shanghai）。资源维护与AI用量排查已通过PR #35合并并完成此前日常部署验收；当前批次已部署，用户已确认本批验收通过，见[本批交付状态](#本批交付状态)；已通过[PR #36](https://github.com/qiye-yuri/ZeroBot-Plugin/pull/36)合并至master。此前R19 包含更新监控运行分项展示、两页草稿摘要与本地撤销、更新监控独立状态刷新、FTB独立状态刷新及此前群聊下载、路径修复；本批部署后页面与服务检查通过，FTB真实查询、下载和群文件接口/列表核对保持此前结论，见[FTB工具与验证范围](ctb.md)及[运行维护](operations.md)。R1～R13及N1～N3已按各批记录合并部署，R13会话插件范围入口见[使用方法](conversation-check.md#设置会话对应的插件范围r13)与[部署验收](self-test.md#r13-合并部署验收)。开发批次编号不是仓库发布版本。

R14文档导航整理已完成，上传及合并状态见[交付记录](github-delivery.md#r14-文档导航整理交付)；本批仅改文档，无程序部署。[R13与R14计划](post-r12-development-plan.md)保留已完成工作包；[R15文档校验工具](post-r14-development-plan.md)与专项测试已实现并合并，使用见[文档链接检查](document-check.md)，上传与合并状态见[交付记录](github-delivery.md#r15-文档校验工具交付)。

[R16 FTB任务状态独立刷新](post-r15-development-plan.md)，已合并部署，使用见[独立刷新任务状态](ctb.md#独立刷新任务状态r16)；上传与合并状态见[交付记录](github-delivery.md#r16-任务状态刷新交付)。

[R17更新监控状态独立刷新](post-r16-development-plan.md)，已合并部署，使用见[独立刷新运行状态](updatewatch.md#独立刷新运行状态r17)，交付见[R17记录](github-delivery.md#r17-运行状态刷新交付)。

[R18两页草稿提示与本地撤销](post-r17-development-plan.md)已合并部署；使用见[FTB草稿](ctb.md#草稿摘要与本地撤销r18)与[更新监控草稿](updatewatch.md#草稿摘要与本地撤销r18)。

[R19更新监控运行状态分项展示](post-r18-development-plan.md)已合并部署；使用见[运行明细](updatewatch.md#运行状态分项展示r19)。

待验收与暂缓统一查阅[当前剩余验收条件](remaining-acceptance.md)：已确认通过的项目不重新列为待验收，钓鱼、真实好友申请与入群邀请等仍按原条件保留；定时整合继续暂缓。[本地画图验收记录](aiimage-local-acceptance.md)区分历史实机验收和本次隔离复验。插件去留以[现行清单](feature-plugin-inventory.md)为准，历史数量不作为当前状态。

## 按操作查找

- [aibot 从提交到回滚](cicd.md) 介绍 GitHub Actions、GHCR 和临时 Linux 主机上的 Docker Compose 演练。

### 安装与运行维护

| 要做的事 | 使用说明 |
| --- | --- |
| 安装、登录和了解后台 | [使用指南](user-guide.md)、[Windows安装与构建](windows-setup.md)、[OneBot连接](onebot-windows.md) |
| 启停服务、升级或回退 | [运行维护](operations.md)、[运行时更新](runtime-security.md) |
| 备份和恢复配置 | [配置备份](backup-restore-2026-10-02.md) |
| 核对日志、模型用量和回复 | [联合观察](combined-observation.md)、[模型请求统计](model-request-statistics.md)、[用量与缓存](model-cache-plan.md)、[日志说明](log-summary.md) |
| 管理开发更新与设备提醒 | [更新监控](updatewatch.md)、[电量提醒](battery-hub.md) |
| 搜索、查询和下载FTB整合包 | [FTB工具](ctb.md) |

### AI配置与诊断

| 要做的事 | 使用说明 |
| --- | --- |
| 核对当前会话为什么响应或不响应 | [会话配置核对](conversation-check.md)、[响应与插件规则](response-status.md)、[AI角色权限](ai-role-permissions.md) |
| 配置模型和各入口参数 | [命名模型](named-models.md)、[模型独立参数](r5-model-parameters.md)、[GPT与群总结入口](r6-model-routes.md) |
| 检查字段和手动测试已保存配置 | [字段检查](ai-config-check.md)、[模型诊断](model-probe.md)、[搜索密钥诊断](search-probe.md) |
| 设置联网搜索和会话角色 | [联网搜索](web-search.md) |
| 设置会话人物、主动接话或引用回复 | [会话人物](conversation-persona.md)、[AI中心与群互动](ai-center.md)、[主动接话与续聊](ai-center.md#按间隔主动接话与相关续聊)、[GPT引用](gpt-quoted-message.md) |
| 根据当天的群聊写日记 | [写群日记](ai-center.md#写群日记) · [带时间戳的隔离联测](self-test.md#群日记带时间戳联测) |
| 使用图片理解和语音 | [Agent识图](agent-vision.md)、[识图配置](deepseek-vision.md)、[群语音](qq-ai-voice.md) |

### 会话记忆与任务

| 要做的事 | 使用说明 |
| --- | --- |
| 查档案、搜索历史并核对来源 | [会话档案](agent-archive.md) |
| 查找、新增、修订或恢复记忆 | [检索与记忆管理](agent-memory.md) |
| 查看任务进度、结果或停止任务 | [任务控制](agent-tasks.md) |
| 了解对话留存和重置边界 | [档案与容量](agent-history-2026-10-03.md) |

### 插件操作

| 要做的事 | 使用说明 |
| --- | --- |
| 按会话进入插件设置 | [范围快捷入口](conversation-check.md#设置会话对应的插件范围r13)、[逐项保存草稿](plugin-save-all.md)、[导出用法](plugin-usage-export.md) |
| 管理群、违禁词和申请事件 | [群管](group-management.md)、[违禁词](antiabuse.md)、[好友申请与群邀请](request-events.md) |
| 使用B站和MC功能 | [B站](bilibili.md)、[MC服务器监控](minecraft-monitor.md) |
| 用图片查找候选来源账号 | [鱼鱼找鸡](fish-find-chicken.md) · [验收与限制](fish-find-chicken-acceptance.md) |
| 在 QQ 画图、重绘或查看队列 | [命令速查](user-guide.md#本地画图和-ai画图) · [本地画图](aiimage-local.md) · [云端画图](aiimage.md) · [QQ 与后台帮助](aiimage-qq-help.md) |
| 使用游戏、塔罗及角色库 | [钓鱼与配对](games-testing.md)、[猜词](word-games.md)、[塔罗与素材](media-plugins.md)、[角色库](role-library.md) |
| 签到、自检或核对消息显示 | [签到与钱包](signin-wallet.md)、[自检与打断复读](status-and-repeat.md)、[发送者显示](message-senders.md) |

## 开发与验收

| 查阅内容 | 入口 |
| --- | --- |
| 当前工作包与开发约定 | [下一批请求覆盖统计计划](post-pr48-development-plan.md)、[本批交付状态](#本批交付状态)、[仓库约定](../../AGENTS.md)、[需求](requirements.md) |
| 自动化、隔离整机和真实验收范围 | [自测记录](self-test.md)、[统一验证方法](agent-integration-test.md)、[真实Agent验收](real-agent-acceptance.md)、[真实模型测试](real-model-test.md) |
| 插件测试条件与已有结果 | [测试方案](feature-test-plan.md)、[结果清单](feature-test-results.md)、[剩余验收条件](remaining-acceptance.md) |
| 文档链接、锚点与检查命令 | [文档链接检查](document-check.md) |
| 提交文件边界及上传流程 | [GitHub交付](github-delivery.md) |

每次功能更新同步使用说明。自动化通过、真实QQ验收、上传、合并和部署分别记录；缺少外部条件不等于无法修复。

## 历史记录

- [原首页归档与记录去向](index-history.md)：保留R14整理前的公开记录、旧入口和阶段数量。
- [开发进度](progress.md)、[交付沿革](github-delivery.md)、[自测记录](self-test.md)：查某批次当时的实现、上传及验收情况。
- [第一版说明](release-v0.1.md)、[AI与Agent交付](release-ai-agent.md)、[M1～M3设计](ai-agent-development.md)：已完成阶段的范围。
- [R18草稿摘要与本地撤销计划](post-r17-development-plan.md)：已完成设计与部署记录。
- [R17更新监控状态刷新计划](post-r16-development-plan.md)：已完成设计与部署记录。
- [R16 FTB状态刷新计划](post-r15-development-plan.md)：已完成阶段的设计与部署记录。
- [R15文档校验计划](post-r14-development-plan.md)：已完成阶段的设计与合并记录。
- [R13与R14计划](post-r12-development-plan.md)：已完成阶段的工作包与验收契约。
- [早期开发计划](next-development-plan.md)、[R1～R4计划](next-stage-development.md)、[R7计划](post-search-development-plan.md)、[R8～R10计划](post-r7-development-plan.md)、[R11～R12计划](post-r10-development-plan.md)：原设计契约与后续完成记录。
- [插件删除沿革](removed-plugins.md)、[问题判定记录](unresolved-features.md)、[上游评估](upstream-review.md)：历史故障与去留依据，不替代当前可用功能清单。

历史记录中的“当前”“待开发”和“未部署”按对应批次理解，不覆盖后来的验收。公开文档只保留使用、开发和验证摘要；凭据、身份、运行数据及私有证据不上传。

资源维护新增本地只读检查，使用见[资源只读检查](resource-maintenance.md)，已部署验收通过。

[AI费用风险提示](model-request-statistics.md#ai费用风险提示2026-10-26)已完成本地实现与测试，复用用量统计，不改变历史预算；已部署验收通过。

资源维护与AI用量提示已完成[第一批本地交付整理](resource-maintenance.md#第一批本地交付范围2026-10-26)，统一自测支持[只读维护专项](agent-integration-test.md#只读维护专项入口2026-10-26)。专项通过不等同完整整机验收；本批已完成日常实机验收，详见对应记录。


任务用量分组已部署并通过用户验收；入口与边界见[按任务查看用量](model-request-statistics.md#按任务查看用量2026-10-26本地实现)。复用近期统计，缺少关联标识的请求独立显示，不改变历史预算。


已导出的用量JSON可用[独立校验工具](model-request-statistics.md#用量报告独立校验2026-10-26本地工具)离线复算，无需调用模型或启动机器人。工具已完成；后台任务分组及资源处理指引已部署并通过用户验收。

## 本批交付状态

2026-10-26：以下四项已完成并于17:26部署。资源指引和任务空窗口/报告已在日常Chrome核对通过；服务列表与非空任务用量已由用户确认验收通过。已通过[PR #36](https://github.com/qiye-yuri/ZeroBot-Plugin/pull/36)合并至master，详情见[部署记录](operations.md#资源指引与任务用量部署验收2026-10-26)。

| 工作项 | 现有功能复用与验证范围 |
| --- | --- |
| [资源异常处理指引](resource-maintenance.md#资源异常处理指引2026-10-26本地实现) | 基于已有只读扫描原因显示建议，复用素材维护脚本说明；页面不执行修复或下载。 |
| [按任务查看用量](model-request-statistics.md#按任务查看用量2026-10-26本地实现) | 使用已有最多256条请求快照与导出入口，按会话和任务隔离；不新增模型调用或持久化。 |
| [独立报告校验](model-request-statistics.md#用量报告独立校验2026-10-26本地工具) | 离线复算分组、缓存和输入排名，兼容旧报告；验证数字一致性，不认证完整账单或业务成功。 |
| 文档与集成检查 | 当前入口和历史记录分开；浏览器实际下载接入独立校验，覆盖多轮多模型、跨会话隔离、重启与空窗口、无效数据清理，并检查修改统计后的报告被拒绝。 |

历史预算保持900000；其他待验收和暂缓项仍按[剩余验收条件](remaining-acceptance.md)执行。本批验收已由用户确认通过；本次只更新记录，不新增付费调用。代码已通过[PR #36](https://github.com/qiye-yuri/ZeroBot-Plugin/pull/36)合并至master。

本批完成[用量问题定位](post-pr36-development-plan.md)：任务筛选/排序和现有校验结果处理说明。已部署并通过空窗口检查，本批用户验收通过；已通过[PR #37](https://github.com/qiye-yuri/ZeroBot-Plugin/pull/37)合并到master，不改变历史预算和其他待验收、暂缓状态。

新增功能的使用步骤见[任务风险筛选与排序](model-request-statistics.md#任务风险筛选与排序)及[校验结果中文说明](model-request-statistics.md#校验结果中文说明本地工具)，当前日常实例已安装本批功能。

最新功能“任务摘要与按需展开”已完成开发、部署及非空实机验收，并通过[PR #40](https://github.com/qiye-yuri/ZeroBot-Plugin/pull/40)合入master。使用见[任务摘要](model-request-statistics.md#任务摘要与按需展开)，范围和交付记录见[自测](self-test.md)与[交付](github-delivery.md)。

上一批设计见[PR47后详细开发计划](post-pr47-development-plan.md)：窗口内请求次数筛选（全部、仅1次、至少2次），4个工作包、10项验收标准，预计3～5小时有效工时。现已实现，最新状态见[验收清单](task-count-filter-acceptance.md)；规划本身不计数。

窗口内请求次数筛选已实现，使用见[次数筛选](model-request-statistics.md#按窗口内请求次数筛选)，测试与部署进度见[本批验收](task-count-filter-acceptance.md)。

本批74项回归、最终隔离及部署独立检查通过，PR #48保持草稿，集中非空验收3/5。

下一批设计见[PR48后详细开发计划](post-pr48-development-plan.md)：筛选结果请求覆盖统计，在匹配组数旁显示匹配任务包含的窗口请求数。4个工作包、10项验收标准，预计2.5～4小时有效工时。现已实现，部署与本轮提前集中验收状态见[本批清单](task-request-coverage-acceptance.md)。

请求覆盖统计使用见[说明](model-request-statistics.md#筛选结果请求覆盖统计)，本轮提前验收累计4项，按实际证据记录后合入。

四项最终交付（2026-10-28）：PR #46～#49已完成集中非空验收并按依赖顺序合入master，75项回归及完整隔离通过，报告下载副本已清理。队列清空0/5；此前草稿/待验收描述为历史阶段。详见[最终记录](task-request-coverage-acceptance.md#四项合入收尾2026-10-28)。

- [本地画图（SD WebUI）](aiimage-local.md)可查看启动方法、文生图、引用重绘、模型选择和可选翻译。

- [AI画图：OpenAI与本地兼容接口](aiimage.md)：独立密钥、地址、模型及接口类型设置。

- [GPT Image 2.5计费核实](aiimage-25-pricing.md)：Flare/Sunburst官方专用计算器、9组价格与预算接入。

- [画图可选项](aiimage-options.md)：2K/4K、自定义尺寸、质量、背景、格式、多张、流式及专用代理。

- [画图QQ帮助](aiimage-qq-help.md)：每个参数的发送格式、取值与示例，可在QQ直接查询。

- [AI画图参考图](aiimage-reference.md)：同条QQ图文输入、图片编辑接口及输入预算。

- [消息撤回状态检查](message-recall.md) · [引用撤回与费用联测](self-test.md#引用撤回与费用联测)


## 链接阅读、深度搜索与独立费用查询

- [链接阅读](link-reading.md)
- [深度搜索](deep-search.md)
- [链接阅读与深度搜索的真实服务测试](link-search-real-tests.md)（维护人员按需启用，可能计费）
- [GPT Image 2.6 静态画图](aiimage-26.md)
- [GIF 动图生成、帧数与预算](aiimage-gif.md)
- [绘图用量、额度和服务商费用](aiimage-usage-costs.md)
- [本批接口整合交付](interface-refactor-delivery.md)


## 语音、OCR与文件问答

[独立ASR](asr.md) · [独立TTS](tts.md) · [OCR](ocr.md) · [文件问答](document-qa.md) · [引用语音](quoted-voice.md)。配置、权限、费用及限制见各使用页；[本批交付范围](voice-document-delivery.md)单独记录验证结果。

维护人员可参考[独立 TTS 的离线检查和真实服务测试](tts-real-test.md)。真实请求单独启用，可能计费。

## 角色卡

登录后台后，可在「会话人物」中保存人物设定快照，再预览并复制到同一机器人的群或私聊。[使用步骤](conversation-persona.md#保存和复用角色卡) · [验证与交付范围](persona-cards-delivery.md)。卡片不包含聊天档案或记忆。
