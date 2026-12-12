# 审查收敛硬加固与防目标漂移

修复 `v5.17.0` 审查收敛门禁在真实高复杂度提案中失明的 5 处结构性漏洞，建立覆盖 Round 0 复验、双轴复审、Fix 数量硬上限、`flowforge verify` 前置联动与反目标漂移规则的闭环防失控防线。

来源方向：[FlowForge 自治工程](../../../../roadmap/flowforge-self.md) — **审查收敛硬加固与防目标漂移**

核心加固范围：
- 修复收敛解析被交错 `## Implementation note` 截断的盲区，建立 Round 0 复验与双轴审查双轨硬上限；
- 建立 Fix 数量两级阶梯（>5 预警、>10 硬阻断）并将单票体积预警线收紧至 64 KiB；
- 联动 `flowforge verify` 在执行外部命令前拦截已触碰未豁免收敛硬上限的票面；
- 在受管审查与实现规范中补齐原文条款锚定、Round 0 复验范围锁、`[Medium]` 定义收窄与单节 `Implementation note` 纪律。
