---
name: expnote
description: 用 `expnote` CLI 维护放在实验旁边的科研路线总览笔记本（`.expnote.json`）：按 `Goal (+ Scenes S#) -> Route -> Flaw -> Lesson + Delta (D#)` 梳理北极星、具体现实观察/目标场景锚点、技术路线、核心矛盾、排除死因与本仓正向小武器（支持打赢公开强基线后一键晋升公共库 `proven_deltas`），支持 `normal`（严审赛马）与 `wild`（纯跨学科癫狂求新，强制 `--novelty`/`--taboo` 防乐高与 2 轮 S 档闪电验活）双模式切换、补丁深度与卡死轻门禁、按 `S/M/L` 成本与阶段引导科研预算分配（Meta Method），以及跨路线火花（`spark`）与防假火花试用期复活（`revive`）。当开展多轮科研探索、算法/模型架构实验、项目目录存在 `.expnote.json`、需要抬头看全局路线或合理分配实验预算、或用户提到 `expnote` /「实验总览器」/「科研笔记」/「癫狂探索模式」时使用。普通单次功能开发与常规代码修复不触发。
---

# expnote：科研路线总览与预算引导

`expnote` 是放在实验旁边的轻量 Go CLI（`~/.local/bin/expnote`，数据保存在项目根目录 `.expnote.json`，向上自动查找）。它不介入训练脚本执行，通过一屏路线总览、轻门禁与预算提示对抗局部上下文的近因偏置。

## 1. 核心心智模型：`Goal (+ Scenes S#) -> Route -> Flaw -> Lesson + Delta (D#)`

- **Goal**：北极星总目标与核心检验标准。
- **Scene (`S1`, `S2`...)**：紧贴 Goal 的具体现实观察与目标涌现场景锚点（记录 `--obs` 现象/现有模型痛点与 `--expect` 期望涌现行为，也支持随手记一句原始观察）。防止只盯着抽象口号或代理总分跑偏；`route` / `log` 可选附 `--scenes S1` / `--emerges S1` 显影 `未触及 / 探索中 / 已涌现`，仅在 `[BUDGET HINT]` 温和提醒盲区场景，**不设硬阻塞门禁**。
- **Route (`R1`, `R2`...)**：直接冲着 Goal 去的完整技术路线（注明绕开什么旧死结 `--solves`、如何端到端接回 Goal `--e2e`、以及**架构天花板自检 `--ceiling`**；可选附 `--scenes` / `--deltas`；未填 `--e2e` 自动标为 `雏形·未接端到端`）。
- **Baseline (`⛨ R#`)**：在 `0->1` 期跑满单路线配额（默认 `4` 轮）但架构天花板有限的路线，通过 `decide R# freeze --lesson "..."` 封存为赛马对照基线（禁止继续微调雕花，专供后续结构不同的新路线同台赛马）。
- **Flaw (`F1`, `F2`...)**：路线暴露的核心矛盾，或攻关该矛盾时引出的下层子矛盾（补丁链）。
- **Lesson（负资产）**：路线修不通被 `abandon` 排除时必填 `--lesson`，永久展示在 `[EXCLUDED ROUTES & LESSONS]`（默认折叠其历史子矛盾，`--all` 可展开），防止重复踩坑。
- **Delta (`D1`, `D2`...，本仓正向小武器)**：探索中挖出的可复用正向机制——即使来源路线 `R1` 整体被 `abandon` 或 `freeze`，也能通过 `expnote delta "小武器名" --from R1 --gain "..." --scope "..." --code "..."` 拆出沉淀到 `[DELTAS]`，供后续路线 via `route --deltas D1` 复用（未复用时仅温和提醒，不设硬门禁）。当某条 `D#` 经同预算受控实验打赢公开强基线后，执行 `expnote delta D1 --promote --key ALPHA-XXX --domain <领域> --beats "打赢的公开强基线"` 一键校验并写入猫咖公共库 `proven_deltas`（写入后自动回读断言），完成「本地孵化 → 跨项目资产」闭环。

## 2. 每轮标准节奏

1. **开工前先抬头看路**：运行 `expnote`，一眼扫清 `phase`、`[SCENES]`、`[YOU ARE HERE]`、`[EXCLUDED ROUTES & LESSONS]`、`[DELTAS]`、`[ROUTES]`、`[HIGHLIGHTS]`、`[ALERTS]`、`[BUDGET HINT]` 以及 `[TEAM ALPHA (proven_deltas)]`（随时可运行 `expnote alpha` 查看团队超越公开基线的私有实证增量与源码入口）。
   - **对照具体场景防刷分跑偏**：若用户提出新的现实/人类观察或具体期望行为，立刻用 `expnote scene` 钉到 `[SCENES]`；立新路线或跑实验时可附 `--scenes S#`，实测涌现时附 `--emerges S#`（仅配合 `--effect support`）自动点亮 `✓ 已涌现`。
   - **路线淘汰时顺手打捞正向小武器**：`abandon` 或 `freeze` 一条路线时，除写清 `--lesson` 死因外，若里面有值得后续路线借用的好组件，立刻 `expnote delta "..." --from R# --gain "..." --code "..."` 留下；成熟打赢公开强基线后用 `expnote delta D# --promote ...` 晋升公共库 `proven_deltas`。
   - **站在团队已有增量上起跑**：立新路线 `expnote route` 或攻关核心矛盾前，必须先对照公开最强 SOTA 与 `expnote alpha` 中已有实证模块，优先直接复用/移植已有最强结构并标明验证边界；新考场跑完后按实测反哺更新 `proven_deltas`（打赢则扩充 `valid_scope` / `verified_projects`，失效则诚实收缩为 `narrowed` 或 `retired`）。
2. **按 Meta Method 选下一刀实验**：
   - **随阶段翻转配比（与同台赛马纪律）**：
     - `0->1 找范式期`（尚无路线通过无卡顿 `M/L` 档端到端验证）：**单路线硬封顶 `4` 轮（`max_route_runs=4`）**，优先**多范式同台赛马（Showdown）**比较结构本质不同的架构，靠量级与结构能力差异胜出，**严禁在低天花板路线上抠 `0.005` 小数点连雕 10 轮**。
     - `1->10 突破放大期`（已有路线最新端到端为 `M/L` 档 `support` 或已 `--resolve`，且旗下无未解卡顿子矛盾）：70–80% 预算集中打穿主路线，留小额 `S` 档防近视探针。
     - `撞墙复审期`（当前分支卡顿、深度 ≥2、或路线触及 `max_route_runs` 硬上限）：冻结当前路线重预算，先做架构天花板拷问——若上限见底直接 `freeze` 封存为赛马基线或 `abandon`，拉出结构本质不同的新路线（优先参考 `expnote alpha`）。
   - **Kill Cheap First**：优先验证「致命程度 / 验证成本」最高的命门前提。
   - **三档解锁禁越级**：`S`（快探针/反例）→ `M`（中等开发对照）→ `L`（长程/正式卷，须已过 `S/M` 且已接回端到端）。
   - **防退化铁律**：`S/M/L` 是各技术路线自身的缩放尺度（深度学习路线的 `S` 档应为 MPS/GPU 跑 2–5 分钟的小型神经原型），**严禁因单核 CPU 跑得快而把需要训练的神经架构路线长期排后，或将真考题降维成低维传统 ML 玩具**。
3. **跑完立刻如实记账**：运行 `expnote log <R#|F#> "做了什么与结果" --effect support|refute|inconclusive --cost S|M|L [--resolve]`。
   - 普通 `--effect support` 不释放矛盾深度；只有证据足够确认矛盾已解决时才加 `--resolve`。
   - 记完自动回显最新总览与预算提示。
4. **触线返回退出码 `2` 时必须显式表态（三阶自发防陷入体系）**：
   - **一阶（补丁深度/连败）**：矛盾深度达上限（默认 `3`）或同节点连续无进展达上限（默认 `3`）→ 必须 `decide` 选择 `continue` / `switch` / `backtrack` / `freeze` / `abandon`。
   - **二阶（单路线硬封顶，默认 `4` 轮）**：`0->1` 期单路线累计探索达 `max_route_runs`（默认 `4`）时**剥夺自批 `continue` 续命权**，必须 `decide R# freeze --lesson "实测战绩与架构天花板"` 封存为赛马基线（或 `abandon`），换结构不同的新路线赛马。
   - **三阶（连封/排 `3` 条路线未破 `0->1` → 物理破框门禁）**：触发 `PREMISE_AUDIT_REQUIRED` / `PARADIGM_SHIFT_REQUIRED`：
     1. 必须先执行 `expnote audit --invariants "..." --bottleneck "..." [--by codex]`——**由冷面证伪官直接从源码/checkpoint/评估脚本提取前几条封闭路线一字未动的物理共享不变件与共同未破核心痛点**（防“鱼看不见水”和文字假破框）；
     2. 新路线必须通过 `expnote route --breaks "..."` 明确物理打破至少一项不变件；
     3. **跨范式赛马只锁外边界（同一原始数据流 + 同等总参数/算力上限 + 同一端到端评估）**，严禁因「控制变量复用旧权重」锁死内部接口，允许且鼓励抛弃旧权重/旧挂钩从零端到端构建新架构；
     4. **破框首轮痛点撬动尺**：带 `--breaks` 的新路线前 1–2 轮优先看能否撬动 `audit` 锁定的共同痛点，不要求首轮就在全套综合分上胜过旧框满级基线。

## 3. 癫狂跨学科探索模式（`expnote mode wild`）

当研究陷入「成熟积木乐高拼装」（如滑窗 + 现成状态层 + 优化器加一行）而需要从 `-1 -> 0` 孵化真正原创的神经/物理新物种时，执行 `expnote mode wild` 切入癫狂求新模式（随时可 `expnote mode normal` 切回严审打榜）：

1. **反平庸乐高硬门禁**：立活跃新物种强制填写 `--novelty`（剥掉现成模块名后真正新造了什么数学/物理计算动力学）与 `--taboo`（本次故意踩碎了哪条主流教条），可选 `--hybrid "R1+R3"` 标明跨物种暴力杂交来源。
2. **2 轮 S 档闪电验「3 条生命体征」（允许暂输 SOTA）**：单物种配额压至 `2` 轮 S 档（不砸重算力 M/L），不拿第一版总分掐死新物种，只验：
   - **真活了**：真实流里不 NaN、不坍缩、loss 真在学；
   - **有反常识奇异信号**：哪怕总分暂落后于打磨十年的 SOTA，在抗遗忘形态、零外层优化器自演化、极低算力、跨阶段涌现等至少一维展现出老架构没有的怪特性；
   - **非换皮**：不是给旧积木起玄学名字。
3. **奇异标本库与跨学科挑衅**：`2` 轮内活且有奇异信号立刻 `decide R# freeze --lesson "体征与奇异信号"` 收进 `[SPECIMENS & BASELINES]`（`🧬` 标示）供跨物种杂交；没活或换皮立刻 `abandon` 速杀。每次 `expnote` 自动轮换输出跨学科放飞挑衅（统计物理、波动干涉、发育生物、计算神经科学、反应-扩散化学、控制论、生态博弈、非平衡热力学、李群几何、自指计算等）。
4. **双 Agent 角色在 `wild` 模式下同步切档**：
   - **架构方（Architect / 异端发明家）**：主动撞碎主流教条、跨学科放飞与暴力杂交，2 轮 S 档闪电验生命体征；
   - **证伪方（Skeptic / 防假疯狂鉴伪官）**：在 `wild` 模式下**禁止因为「总分暂输 SOTA」枪毙新物种**，专门负责一刀扒皮“换皮乐高”与排查 NaN/泄漏/假信号；真活且真怪异则放行收标本或杂交。孵出真物种后再切 `expnote mode normal` 正面多种子撞 SOTA。

## 4. 跨路线火花与防假火花复活

- **随手接住灵感（不打断主线）**：在 `R6/F9` 发现某结论可能破除已排除路线 `R3` 的死因时，执行 `expnote spark R3 --from F9 "原因"`（或在 `log` 时附 `--sparks R3`）。总览会在 `R3` 死因下点亮 `💡 跨路火花`。
- **凭新证据进入试用期复活**：`expnote decide R3 revive --from F9 --reason "..."`（默认只批 `1` 轮 `S` 档试用预算，最多 `2` 轮）。
  - **试用期内禁止向下派生新 `flaw`**，只允许直接验证是否打破原死因。
  - 验证有效（`log R3 --effect support`）自动转正，火花标为 `verified`。
  - 假火花失败（`refute` / `inconclusive`）立刻触发红灯要求 `abandon`，火花自动标为 `disproved` 熄灯留疤，且**永久拦截用同一来源 `--from F9` 二次复活**。
  - 未复活前已证伪的误判火花可用 `expnote spark R3 --from F9 --dismiss "原因"` 熄灭。

## 5. 命令速查

```bash
expnote                                   # 一屏路线总览（默认折叠已排除路线子树）
expnote status [--check] [--all]          # --all 展开历史矛盾；--check 遇严重告警返回 2
expnote mode [normal|wild]                # 查看或切换模式（wild=癫狂跨学科求新，强制 --novelty/--taboo，2 轮 S 档闪电验活）
expnote init "研究总目标" [--mode normal|wild] [--max-depth 3] [--max-stall 3] [--max-route-runs 4] [--wild-route-runs 2] [--max-paradigm-routes 3]
expnote scene ["场景标题或观察"] [--obs "观察到的现象/痛点"] [--expect "期望涌现行为"] [--all]
expnote scene <S#> [--title/--obs/--expect] [--emerge --by R# --evidence "..."] [--retire "原因"] [--reopen]
expnote delta ["小武器/机制名"] [--from R#] [--gain "实测收益"] [--scope "适用边界"] [--code "源码入口"] [--all]
expnote delta <D#> [--title/--from/--gain/--scope/--code] [--promote --key ALPHA-XXX --domain <领域> --beats "打赢的公开强基线"] [--retire "原因"] [--reopen]
expnote route "路线构想" [--scenes S1,S2] [--deltas D1,D2] [--novelty "新动力学"] [--taboo "踩碎教条"] [--hybrid "R1+R3"] [--breaks "打破的物理不变件"] [--solves "绕开什么"] [--e2e "如何接回目标"] [--ceiling "架构天花板自检"] [--tag potential|interesting --why "..."] [--candidate]
expnote audit --invariants "源码/权重物理共享不变件" --bottleneck "共同未破核心痛点" [--by codex]
expnote flaw "核心矛盾/攻关" --under <R#|F#> [--tag ... --why "..."] [--no-focus]
expnote log <R#|F#> "实验与结果" --effect support|refute|inconclusive [--cost S|M|L] [--scenes S1] [--emerges S1] [--sparks <目标ID>] [--resolve] [--quiet]
expnote tag <R#|F#> <potential|interesting|none> [--why "..."]
expnote spark <目标ID> --from <来源ID> "说明" [--dismiss]
expnote decide <R#|F#> <continue|switch|backtrack|freeze|abandon|revive> [--to <ID>] [--from <ID>] [--budget N --stop-if "..."] [--lesson "..."] [--reason "..."]
expnote show <R#|F#|S#|D#>                # 查看单节点、具体场景或本仓正向小武器的完整记录与关联历史
expnote alpha [delta_key]                 # 查看公共库 proven_deltas 团队超越公开 SOTA 的私有实证增量与源码入口
```

## 6. 协作约定

- 退出码：`0` 正常、`1` 参数或读写错误、`2` 触发门禁。
- `.expnote.json` 建议写入 `.git/info/exclude`，避免污染项目 `git status`。
- 多 Agent 同仓协作时，按交接轮流更新 `.expnote.json`，不要并发抢写。
- **双 Agent 科研分工边界（防越修越细）**：将「架构跃迁（Architect）」与「冷面证伪（Skeptic）」解耦——审校方专注复算真假、抓反例与打一刀杀手测试并输出根因尸检，不顺手牵引多轮局部细化微调；统筹/架构方拿到尸检后在单路线 `4` 轮配额内直接做大颗粒度结构跃迁或 `freeze/abandon` 换范式，不顺着审计细项抠小数点。
