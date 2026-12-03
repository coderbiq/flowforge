# 审查收敛闸门、防验证膨胀与人机去黑话

建立确定性的审查收敛闸门（CLI 轮次/返工诊断 + 非阻塞 Low 发现批量延期机制）、防验证工程喧宾夺主护栏，并将面向用户的进度汇报、问题拆解与裁决请示统一收口为业务大白话规范，终结「代码已通过却陷入十轮复审与 GB 级证据垃圾」的效率黑洞。

来源方向：[FlowForge 自治工程](../../../../roadmap/flowforge-self.md) — **审查收敛闸门、防验证膨胀与人机去黑话**

孵化备注（跨节点约束）：
- 复用已交付节点「CLI 确定性验收与编排下沉」产出的 `flowforge verify`（含 `.flowforge/verify-logs/` 完整日志与 3 次连续失败熔断）与 `flowforge journal record` 作为机械底座；
- 下游兄弟节点「真实约束前置探针与端到端可用性验收」将承接“做对方向/真机可用”，本节点聚焦“守住 Critical/High 底线的同时终结非阻塞尾旋、验证膨胀与黑话沟通摩擦”，不削弱关键缺陷拦截；
- 遵守 `AGENTS.md` 核心边界：不修改 Issue Schema 头规范、CLI 不接收大段长文本、`assets/` 严禁写入本仓主机拓扑。

requirement authority 由 align 建立
