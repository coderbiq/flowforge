# Real-World Probes and E2E Gates

> 孵化自路线图节点 [真实约束前置探针与端到端可用性验收](../../../../roadmap/flowforge-self.md#flowforge-self-map)

聚焦单提案内「防 mock 全绿但真机不可用」与「防一次性大批量切票/脏树混杂」四件套：

1. **受限环境合法中间态 `pending-verify`**：静态双轴审查已收敛但本地跑不了真实环境验证时，脱离 `open` 死锁，在 `frontier`/`status` 独立呈现，并默认阻断下游硬依赖与 `proposal close` 归档，补跑真机通过后转 `closed`。
2. **风险分级前置探针与端到端真机验收门**：在设计/规划/实现/审查契约中区分 `external-runtime` 与 `internal-only`；涉及外部依赖或真实运行入口时，强制开工前真机约束探针与收口真机/端到端验收；纯内部重构与纯文档声明豁免。
3. **渐进式切票预算告警（`ticket-batch-sprawl`）**：单提案活跃未完成票数超预算（默认 `6` 张，可配置）时 `flowforge check` 报 warning，引导按波次先打通端到端最小骨架。
4. **提交边界与 `Write set` 越界校验**：`flowforge verify` 自动记录 Git `HEAD`/脏树状态并在检测到 `Write set:` 之外的脏改动时拒绝勾选（退出码 `4`）；Review 强制要求具体 commit SHA 作为 `Fixed point`。

## Authority Index

- Requirement: [requirements.md](requirements.md) (rev 1)
- Solution Design: [design.md](design.md) (rev 1)
- Journal: [journal.md](journal.md)
