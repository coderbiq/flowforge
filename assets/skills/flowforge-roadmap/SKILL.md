---
name: flowforge-roadmap
description: Manage long-horizon roadmap direction files (<docs_dir>/roadmap/*.md) above proposals, hatch mature nodes into immutable v6 proposals, and reconcile progress via flowforge status.
---

# Roadmap Direction Trees

Keep `<docs_dir>/roadmap/<name>.md` as a thin intent tree above proposals (`flowforge.role: map`).

```markdown
---
flowforge:
  schema: 1
  role: map
---
# <Direction Title>

## 意图
Why this direction exists.

## 边界
What belongs here vs elsewhere.

## 树
- **<Node title>**: one-line outcome
  → [slug](../proposals/2026/12/<slug>/README.md)
```

## Rules

- Links use immutable `<YYYY>/<MM>/<slug>/README.md` paths — they never break when proposals complete.
- One node hatches at most one proposal via `flowforge proposal new <slug> --module <mod> --roadmap <dir>#<node>`.
- Run `flowforge status` to derive node states (`概要` / `已孵化·分析中` / `分析完成` / `实施中 n/m` / `已交付` / `死链`) and detect orphan active proposals.
- Run `flowforge check` to catch `roadmap-dead-link` warnings.
