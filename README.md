# expnote

独立、零外部依赖的全局多目标科研路线总览笔记本 CLI（纯 Go 标准库，统一全局存储 `~/.expnote/store.json`，支持 `flock` 并发安全写盘，不依赖任何宿主或外部数据库）。

## 核心心智模型：`Global Store -> Goal (G#) + Scene (S#) + Delta (D#) + Clue (C#) -> Route (R#) -> Flaw (F#) -> Lesson`

科研常常在多个相似目标之间演进，灵感也随时可能出现在任意文件夹或聊天会话里。`expnote` 将所有科研资产统一收纳在全局单库 `~/.expnote/store.json`（可用 `EXPNOTE_HOME` 或 `-f/--file` 覆写），全部对象采用全局唯一编号：

1. **Goal (`G1`, `G2`... + slug)**：多个并行研究北极星目标。每个目标可绑定 `0 ~ N` 个代码目录（`0` 目录即纯想法目标；绑定目录后，在对应目录及其子目录内运行 `expnote` 会自动聚焦该目标；在任意未绑定目录运行 `expnote` 显示全局多目标指挥台）。
2. **Scene (`S1`, `S2`... 现实观察 / 目标场景 / 随手灵感)**：
   - 在已绑定目录或指定 `-g <slug>` 时记入对应目标；
   - 在**任意未绑定目录**直接执行 `expnote scene "..."` 时自动落为**全局未归属灵感**（无需先建仓库或切目录，不报错拦人），随时可 `--attach <goal>` 挂到 1 个或多个目标，或直接被任意目标的 `route --scenes S#` / `log --scenes S#` 自动认领。
   - 总览自动显影 `未触及 / 探索中 / 已涌现`，仅在 `[BUDGET HINT]` 温和提醒空白场景，不设硬门禁。
3. **Delta (`D1`, `D2`... 单轨统一正向武器库)**：
   - 所有可复用正向机制统一存在全局 `Delta` 池，不再区分本地与外部两套库，按状态单轨升级：`active`（拆出的有效小机制）→ `proven`（打赢公开强基线，必填 `--domain / --beats / --gain / --scope / --code` 门禁）→ `narrowed`（更严苛考场收缩边界）→ `retired`。
   - **任意目标的路线都能直接通过 `route --deltas D#` 跨目标复用**；跨目标复用与验证记录由路线引用自动汇聚。
   - `expnote alpha [D#|KEY]` 随时查阅所有 `proven/narrowed` 实证武器与源码入口；在 `0->1` / 撞墙复审期自动推送到总览底部。
4. **Route (`R#`)、Flaw (`F#`) 与 Lesson（负资产）**：
   - 任何目录、任何会话下，凭借全局唯一的 `R#` / `F#` 可直接执行 `claim`、`unclaim`、`flaw --under`、`log`、`tag`、`spark`、`decide`、`show`，无需先 `cd` 或指定 `-g`。
   - 总览默认将 **`[IN FLIGHT]`（并行推进中）** 与 **`[IDEA POOL]`（待验点子池）** 置顶，历史已封存基线与死因教训默认展示精简摘要（完整全文见 `--all` 或 `expnote show <R#>`）。
   - `abandon` 排除路线必填 `--lesson` 死因教训，永久留在 `[EXCLUDED ROUTES & LESSONS]`；`freeze` 封存为 `[BASELINES]` 赛马对照基线。
5. **多话题并发协作（`idea` + `claim` / `unclaim`）**：
   - 同一研究目标支持多个独立会话并行推进：发散会话并发用 `expnote idea "..."`（等价 `route --candidate`）往 `[IDEA POOL]` 投喂新物种/备选构想；实验会话用 `expnote claim <R#> --by <名称> [--note "..."]` 在 `flock` 锁内原子认领进入 `[IN FLIGHT]`（若已被他人领走直接返回退出码 `2` 防撞车，确认停摆后可 `--force` 接管，`unclaim` 释放认领）。
   - 单条路线的触顶/连败/深度红灯仅阻塞自身支线，不连坐拦截其他并发路线或新点子；非认领人（如独立审校者）执行 `log` 不被硬拦，仅提示当前认领人；所有命令支持 `--by` 或环境变量 `EXPNOTE_ACTOR` 记录参与者。
6. **三阶轻门禁与 Meta Method 预算引导**：
   - 限制单条路线未解决矛盾深度（默认 `3`）、同节点连败阻尼（默认 `3`）、以及 `0->1` 期单路线探索硬上限（默认 `4` 轮，到期剥夺自批 `continue` 权，强制 `freeze` 或 `abandon`）。
   - 连续封闭 `3` 条路线未破 `0->1` 触发三阶破框审计：`expnote audit --invariants "..." --bottleneck "..."` + `expnote route --breaks "..."`。
   - `log` 支持 `--cost S|M|L`（默认 `S`），自动推断所处阶段（`0->1 找范式期` / `1->10 突破放大期` / `撞墙复审期` / `WILD`）并输出 `[BUDGET HINT]`。
7. **跨路线 / 跨目标火花与防假火花复活（`spark` + `revive`）**：
   - `expnote spark R3 --from F15 "..."` 支持同一目标内或**跨目标**挂灵感火花；`decide R3 revive --from F15` 进入 `1` 轮 `S` 档试用期（禁止向下派生 `flaw`），失败则熄灯标 `disproved` 并永久拦截同来源二次复活。
8. **癫狂跨学科探索模式（`expnote mode wild`）与外部论文线索（`scout` + `clue`）**：
   - 按目标独立切换 `normal` / `wild`：`wild` 对活跃路线与 `[IDEA POOL]` 点子池均强制 `--novelty` + `--taboo`（可选 `--hybrid`）防乐高水货，单物种压至 `2` 轮 S 档闪电验活，活且怪则 `freeze` 收进 `🧬` 奇异标本库。
   - **纯 Go 外部论文寻迹（`expnote scout`）**：零第三方依赖直连 arXiv Atom API 与 OpenAlex 引文图（支持可选环境变量 `OPENALEX_API_KEY`），一键扫跨学科最新前沿（如 `--cat q-bio.NC,cond-mat.dis-nn,nlin.AO`），并沿 `--refs`（往回挖参考文献/原始机理，支持 `--sort oldest|cited|recent`）、`--cited`（往前追施引魔改与反驳）与 `--related`（横向跨题跳转）顺藤摸瓜挖「论文的论文」；检索结果自动标注本地已有 `C#` 状态（`--hide-seen` 过滤已读）。
   - **外部线索池（`Clue C1, C2...`）与空想防呆**：用 `expnote clue` 将剥掉包装后的核心机制沉淀进轻量线索池（自动按标准化的 arXiv/DOI/OpenAlex ID 去重，记录 `--from C# --rel ref|cited_by|related` 引文血缘，支持 `--dead --reason "..."` 防重）；`wild` 模式总览的 `[WILD PROVOCATION]` 双轨随机推送「12 门跨学科挑衅 × 待消化外部论文火种 `C#`」，连续 3 个新物种未挂外部线索时在 `[WILD MODE]` 温和提示防近亲繁殖，立点子/路线可用 `--clues C#` 溯源挂钩。
9. **跨目标检索与旧笔记本无损迁移**：
   - `expnote search <关键词>` 一键跨全部目标搜索路线、死因教训、场景、武器和外部论文线索。
   - `expnote import <old/.expnote.json>` 无损导入旧版单项目笔记本（自动重映射全套 ID 并绑定目录）；`expnote import --deltas-json <file.json>` 幂等导入外部 JSON 实证武器列表。

## 构建与安装

```bash
go build -o ~/.local/bin/expnote ./cmd/expnote
```

## 快速上手

```bash
# 1. 创建目标（可绑目录，也可纯想法不绑）
expnote goal add "流式持续学习原生神经内核" --slug live-mind --dir ~/repos/live-mind
expnote goal add "跨模态世界模型记忆压缩" --slug world-model   # 纯想法目标，暂不绑目录

# 2. 在绑定目录里直接敲 expnote：自动聚焦对应目标
cd ~/repos/live-mind && expnote

# 3. 在任意文件夹/会话里灵感来了：
cd ~ && expnote                                         # 查看全局多目标指挥台
expnote scene "记忆模糊触发动态重查" \
  --obs "人靠遗忘模糊触发重查，大模型高置信无时间感" \
  --expect "旧事实随时间自然降置信，不确定时主动核验"   # 自动记入全局未归属灵感 S1

# 4. 外部论文寻迹与引文顺藤摸瓜（为癫狂模式注入外部前沿熵源）
expnote scout "synaptic plasticity" --cat q-bio.NC,cond-mat.dis-nn -n 6
expnote scout --refs 2501.00663 --sort oldest -n 8      # 往回挖原始机理根论文
expnote scout --cited 2501.00663 --sort recent -n 8     # 往前追最新魔改与反驳
expnote -g live-mind clue "Memory Formation in Adaptive Mechanical Networks" \
  --source arxiv:2612.16764 --year 2026 --field q-bio.NC \
  --mech "双稳态力学神经元经忆阻突触形成多稳态正交记忆流形"

# 5. 多话题并发：发散会话投喂点子池（可挂 --clues C#），实验会话原子认领开跑
expnote -g live-mind idea "耗散晶格场" --novelty "负自由能耗散沉淀慢吸引子" --taboo "禁用外层AdamW" --clues C1 --by cat-a
expnote claim R1 --by cat-b --note "S档2轮验活"
expnote unclaim R1 --by cat-b

# 6. 跨目标立路线、复用全局场景与武器
expnote -g live-mind route "弹性慢快权重" --scenes S1 --deltas D1 --e2e "多域流交互递减曲线" --by cat-b

# 7. 任意目录凭借全局 ID 直接记录实验、下钻矛盾、跨目标挂火花
expnote flaw "长流权重漂移" --under R1 --by cat-b
expnote log F1 "正交保护后漂移归零" --effect support --cost S --emerges S1 --resolve --by cat-b
expnote spark R3 --from F1 "该正交保护可能解开 R3 的长流漂移死因"

# 8. 沉淀可复用小武器 & 打赢公开强基线后原地升级为 proven
expnote delta "时间熵不确定性衰减门" --from R1 --gain "漂移重查召回 +34%" --scope "单流已测" --code "src/mem/decay.py:18"
expnote delta D4 --prove --key ALPHA-DECAY --domain streaming-memory --beats "Transformer+EMA"

# 9. 全局检索、查看实证武器与详情
expnote search "正交"
expnote alpha
expnote show R1
expnote show C1
expnote show S1
expnote show D1
```

## 退出码

- `0`：正常
- `1`：参数或 I/O 错误
- `2`：触发笔记本轻门禁（补丁链超深 / 连续无进展待表态 / 路线触顶 / 三阶破框 / WILD 防乐高 / 并发认领冲突 / `status --check` 存在严重告警）
