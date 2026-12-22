---
name: expnote
description: 用独立的全局多目标 `expnote` CLI（`~/.expnote/store.json`，零外部依赖）维护科研路线总览与跨目标资产：按 `Global Store -> Goal (G#) + Scene (S#) + Delta (D#) + Clue (C#) -> Route (R#) -> Flaw (F#) -> Lesson` 统一管理多个研究目标、具体现实观察与任意会话随手记的全局灵感（`S#`）、外部前沿论文与引文漫步线索池（`C#` + 纯 Go `scout` 查 arXiv 与 OpenAlex「论文的论文」）、技术路线、核心矛盾、排除死因与单轨全局正向武器库（`D#`，`active -> proven -> narrowed/retired`，跨目标直接复用），支持 `normal`（严审赛马）与 `wild`（纯跨学科癫狂求新）双模式切换、三阶轻门禁、Meta Method 预算引导，以及跨路线/跨目标火花（`spark`）与防假火花试用期复活（`revive`）。当开展多轮科研探索、算法/模型架构实验、在任意目录或会话记录科研灵感、寻迹 arXiv 前沿论文与引文链、需要跨目标复用机制或抬头看全局路线与预算分配、或用户提到 `expnote` /「实验总览器」/「科研笔记」/「癫狂探索模式」时使用。普通单次功能开发与常规代码修复不触发。
---

# expnote：独立全局多目标科研路线总览与预算引导

`expnote` 是完全独立、零外部依赖的轻量 Go CLI（`~/.local/bin/expnote`），数据统一存储在全局单库 **`~/.expnote/store.json`**（支持 `EXPNOTE_HOME` / `-f` 覆写，内置 `flock` 并发安全写盘，与任何宿主工具或外部数据库解耦）。它不介入训练脚本执行，通过全局多目标指挥台、单目标一屏路线总览、轻门禁与预算提示对抗局部上下文的近因偏置。

## 1. 核心心智模型：`Global Store -> Goal (G#) + Scene (S#) + Delta (D#) + Clue (C#) -> Route (R#) -> Flaw (F#) -> Lesson`

- **Goal (`G1`, `G2`... + slug)**：多个并行研究北极星目标，每个目标可绑定 `0 ~ N` 个项目目录（`0` 目录即纯想法目标）。在已绑定目录及其子目录里运行 `expnote` 自动聚焦对应目标；在任意未绑定目录运行 `expnote` 展示**全局多目标指挥台**（所有目标阶段/投入/告警、全局未归属灵感、`proven` 武器）。
- **Scene (`S1`, `S2`... 具体场景与随手灵感)**：紧贴北极星的现实观察与期望涌现行为（`--obs` / `--expect`，也可只记一句话）。
  - 在绑定目录或指定 `-g <slug>` 时自动挂入该目标；
  - 在**任意未绑定目录/聊天会话**直接 `expnote scene "..."` 自动落为**全局未归属灵感**（不拦人，不强迫先选项目）；之后可用 `--attach <slug>` 挂到 1 个或多个目标，或在任意目标 `route --scenes S#` / `log --scenes S#` 时自动认领关联。
  - `route` / `log` 可选附 `--scenes S#` / `--emerges S#` 显影 `未触及 / 探索中 / 已涌现`，仅在 `[BUDGET HINT]` 温和提醒空白场景，不设硬门禁。
- **Delta (`D1`, `D2`... 单轨全局正向武器库)**：所有可复用正向机制统一存在全局 `Delta` 池，单轨分级演进：
  - `active`：从某条路线（哪怕该路线整体已 `abandon` / `freeze`）拆出的有效小机制，**任意目标的新路线均可直接通过 `route --deltas D#` 跨目标复用**；
  - `proven`：经同预算受控实验打赢公开强基线后，执行 `expnote delta D# --prove --domain <领域> --beats "打赢的公开强基线" --gain "..." --scope "..." --code "..." [--key ALPHA-XXX]` 原地升级（严格校验必填门禁）；
  - `narrowed` / `retired`：在跨目标更严苛考场发现边界收缩时 `expnote delta D# --narrow --scope "..."`，失效或被替代时 `--retire "原因"`。
  - `expnote alpha [D#|KEY]` 随时查阅所有 `proven/narrowed` 实证武器与跨目标验证记录。
- **Clue (`C1`, `C2`... 外部论文与引文顺藤线索池)**：不做重型文献库，只沉淀**剥掉包装后的可借外部机制**（`--source` 标准化 arXiv/DOI/OpenAlex/URL 自动防重，`--mech` 写一句话动力学原语，`--from C# --rel ref|cited_by|related` 记录“论文的论文”引文血缘；水文用 `--dead --reason "..."` 登记防重复读）。配合内置纯 Go `expnote scout` 直查 arXiv 前沿与 OpenAlex 引文图，为发散持续注入外部高熵火种；`idea` / `route` 用 `--clues C#` 溯源挂钩并自动推进 `open -> used`。
- **Route (`R#`)、Baseline (`⛨ R#`)、Flaw (`F#`) 与 Lesson**：
  - 所有 `R#` / `F#` 全局 ID 唯一：在**任意目录/会话**下执行 `claim`、`unclaim`、`flaw --under R#`、`log R#`、`tag`、`spark`、`decide`、`show` 均自动定位所属目标，无需切目录或传 `-g`。
  - 总览默认将 **`[IN FLIGHT]`（并行推进中）** 与 **`[IDEA POOL]`（待验点子池）** 置顶，历史已封存标本/基线与死路教训默认精简展示摘要（`--all` 或 `show R#` 看完整原文）。
  - `abandon` 必填 `--lesson` 死因教训永久留在 `[EXCLUDED ROUTES & LESSONS]`；`freeze` 封存为 `[BASELINES]` 赛马对照基线。

## 2. 每轮标准节奏

1. **开工前先抬头看路**：
   - 在项目目录内运行 `expnote` 看当前目标一屏总览；在任意目录运行 `expnote`（或 `expnote --global`）看全局多目标态势，必要时 `expnote search <关键词>` 查相似目标的既有教训与机制。
   - **随手接住灵感**：用户在任意对话里冒出新的现实观察、痛点或涌现设想，立刻 `expnote scene "..."` 落盘（明确目标就附 `-g <slug>`，暂未归属就直接记成全局 `S#`）。
   - **路线淘汰时顺手打捞小武器**：`abandon` 或 `freeze` 一条路线时，除写清 `--lesson` 死因外，若里面有值得后续路线或隔壁目标借用的好组件，立刻 `expnote delta "..." --from R# --gain "..." --scope "..." --code "..."` 沉淀进全局武器库；打赢公开强基线后原地 `--prove` 升级。
   - **站在已有实证增量上起跑**：立新路线 `expnote route` 或攻关核心矛盾前，先看 `expnote alpha` 与 `expnote delta`，优先跨目标直接复用已有有效机制（`--deltas D#`），并在更严苛考场实测反哺（用 `--narrow` / `--retire` 诚实更新适用边界）。
2. **按 Meta Method 选下一刀实验**：
   - **随阶段翻转配比（与同台赛马纪律）**：
     - `0->1 找范式期`（尚无路线通过无卡顿 `M/L` 档端到端验证）：**单路线硬封顶 `4` 轮（`max_route_runs=4`）**，优先**多范式同台赛马（Showdown）**比较结构本质不同的架构，严禁在低天花板路线上抠 `0.005` 小数点连雕 10 轮。
     - `1->10 突破放大期`（已有路线最新端到端为 `M/L` 档 `support` 或已 `--resolve`，且旗下无未解卡顿子矛盾）：70–80% 预算集中打穿主路线，留小额 `S` 档防近视探针。
     - `撞墙复审期`（当前分支卡顿、深度 ≥2、或触及 `max_route_runs` 硬上限）：冻结当前路线重预算，先做架构天花板拷问——上限见底直接 `freeze` 或 `abandon`，拉出结构本质不同的新路线（优先参考 `[PROVEN DELTAS]`）。
   - **Kill Cheap First**：优先验证「致命程度 / 验证成本」最高的命门前提。
   - **三档解锁禁越级**：`S`（快探针/反例）→ `M`（中等开发对照）→ `L`（长程/正式卷，须已过 `S/M` 且已接回端到端）。
   - **防退化铁律**：`S/M/L` 是各技术路线自身的缩放尺度，严禁因单核 CPU 跑得快而把需要训练的神经架构路线长期排后，或将真考题降维成低维传统 ML 玩具。
3. **跑完立刻如实记账**：运行 `expnote log <R#|F#> "做了什么与结果" --effect support|refute|inconclusive --cost S|M|L [--scenes S#] [--emerges S#] [--fails S#] [--pos "..."] [--neg "..."] [--resolve]`。
   - 普通 `--effect support` 不释放矛盾深度；只有证据足够确认矛盾已解决时才加 `--resolve`。
   - 推荐用 `--emerges S#` 记正向打通的考题、`--fails S#` 记反向翻车的考题，用 `--pos` / `--neg` 分离正向收获与反向短板边界（`decide freeze/abandon` 同样支持 `--pos` / `--neg`）。
4. **触线返回退出码 `2` 时必须显式表态（三阶自发防陷入体系）**：
   - **一阶（补丁深度/连败）**：矛盾深度达上限（默认 `3`）或同节点连续无进展达上限（默认 `3`）→ 必须 `decide` 选择 `continue` / `switch` / `backtrack` / `freeze` / `abandon`。
   - **二阶（单路线硬封顶，默认 `4` 轮）**：`0->1` 期单路线累计探索达 `max_route_runs`（默认 `4`）时**剥夺自批 `continue` 续命权**，必须 `decide R# freeze --lesson "实测战绩与架构天花板"` 封存为赛马基线（或 `abandon`），换结构不同的新路线赛马。
   - **三阶（连封/排 `3` 条路线未破 `0->1` → 物理破框门禁）**：触发 `PREMISE_AUDIT_REQUIRED` / `PARADIGM_SHIFT_REQUIRED`：
     1. 必须先执行 `expnote audit --invariants "..." --bottleneck "..." [--by codex]`——由冷面证伪官直接从源码/checkpoint/评估脚本提取前几条封闭路线共同未动的物理共享不变件与共同未破核心痛点；
     2. 新路线必须通过 `expnote route --breaks "..."` 明确物理打破至少一项不变件；
     3. 跨范式赛马只锁外边界（同一原始数据流 + 同等总参数/算力上限 + 同一端到端评估），允许抛弃旧权重与旧接口从零构建；
     4. 破框首轮优先用「痛点撬动尺」检验是否撬动共同痛点，不要求首轮全套综合分碾压满级旧基线。

## 3. 癫狂跨学科探索模式（`expnote mode wild`）与多话题并发协作

当研究陷入「成熟积木乐高拼装」而需要从 `-1 -> 0` 孵化真正原创的神经/物理新物种时，执行 `expnote [-g slug] mode wild` 切入癫狂求新模式（随时可 `expnote mode normal` 切回严审打榜）：

1. **反平庸乐高硬门禁（覆盖活跃路线与点子池）**：立活跃新物种或往点子池投喂想法（`expnote idea` / `route --candidate`）均强制填写 `--novelty`（剥掉现成模块名后真正新造了什么数学/物理计算动力学）与 `--taboo`（故意踩碎的主流教条），可选 `--hybrid "R1+R3"` 标明跨物种暴力杂交来源。
2. **2 轮 S 档闪电验「3 条生命体征」（允许暂输 SOTA）**：单物种配额压至 `2` 轮 S 档，只验：①真活了（不 NaN/不坍缩/loss 真在学）②有反常识奇异信号 ③非换皮乐高。
3. **统一原料池、奇异标本回流与外部论文寻迹（打破内部空转与双线孤岛）**：
   - **外部论文 `C#` 与自研拆出武器 `D#` 属于同一个统一原料池**，不人为割裂为「纯自研线」与「外源论文线」两座孤岛：立新方案时鼓励自由跨界混搭（同时挂 `--clues C#` + `--deltas D#` 或 `--hybrid`）。
   - `2` 轮内活且有奇异信号立刻 `decide R# freeze --pos "正向体征" --neg "短板边界"`（兼容 `--lesson`）收进 `[SPECIMENS & BASELINES]`（`🧬`），并顺手将独立有效的原语 `expnote delta "..." --from R#` 拆回统一原料池供所有后续方案复用；没活或换皮立刻 `abandon` 速杀；
   - **三路外部寻迹（`expnote scout`）**：
     1. **跨学科前沿直扫**：用物理/神经/动力系统基础词（而非 AI 顶会黑话）扫 arXiv 非纯 AI 板块，如 `expnote scout "synaptic plasticity" --cat q-bio.NC,cond-mat.dis-nn,nlin.AO`；
     2. **顺藤摸瓜挖「论文的论文」**：对任意种子论文或已有 `C#`，用 `expnote scout --refs <id|C#> --sort oldest|cited|recent` 往回挖原始动力学根论文，用 `--cited <id|C#> --sort recent|cited` 往前追最新魔改与反驳，用 `--related <id|C#>` 横向跨题跳转；
     3. **提炼沉淀防重**：看完摘要后，只把真正有奇异机制的浓缩录入 `expnote clue "标题" --source <id> --mech "核心动力学" [--from C# --rel ref]`；看完确认是水文/换皮乐高的直接 `--dead --reason "..."` 记账防重（后续 `scout` 自动亮 `[🔎已收录]` / `[×已排除]` 徽章，支持 `--hide-seen`）。
   - **双轨挑衅与空想软提醒**：`wild` 总览的 `[WILD PROVOCATION]` 同时随机推送「12 门跨学科挑衅 × 待消化外部线索火种 `C#`」；若连续 `3` 个新物种未挂外部线索（`--clues`），`[WILD MODE]` 自动亮起外部熵源提醒（软引导不设硬门禁，保留纯第一性原理野路子）。
4. **多话题并发分工（侦察 × 发散池 × 原子认领 × 实时公告板 × 背靠背复核）**：
   - **侦察会话**：专注 `expnote scout` 扫跨学科 arXiv + 顺 `--refs`/`--cited` 挖 1–2 跳，把高信噪比机制投喂进 `C#` 线索池（水文标 `dead` 防重）。
   - **发散会话**：看 `expnote` 现状（`[BOARD]`、`[IN FLIGHT]`、`[IDEA POOL]`、`[EXTERNAL CLUES]`、标本与死路），用 `expnote idea "新物种" --novelty "..." --taboo "..." [--clues C#] --by <名>` 并发投喂待验点子池，不占实验坑、互不挡路。
   - **实验会话（带事前预期与工作区提示）**：先 `expnote claim <R#> --by <名> [--expect "跑前押注预期"] [--worktree "wt-r#"] [--note "S档验活"]` 原子认领再写代码跑实验——在 `flock` 内防撞车，若刚被别的会话领走返回退出码 `2`（`ALREADY_CLAIMED`）；`--expect` 会在下次 `expnote log` 时自动快照进该条 `Run` 并清零待重设，防事后找补并凸显预期偏差。放弃可 `unclaim`（0 轮自动退回点子池）；`freeze` / `abandon` 自动释放认领。
   - **轻量实时公告板（`B#`）**：半路发现考场标答毒药、底层数值边界、资源占用或需要下发异构破框约束（类似 Group B 反向约束）时，执行 `expnote post "短消息" --kind warn|tip|directive|sync [--ref R#,M#] [--pin] --by <名>`（`directive` 默认置顶 📌，总览只露置顶 + 最近 5 条防刷屏，处理完 `expnote post B# --resolve` 撤下）。
   - **背靠背独立复核（`expnote verify`）**：对 `R#`/`F#`/`D#`/`M#` 记录 `--pass` 或 `--challenge` 与原始 `--evidence`，硬校验最新产物执行者不可自签 `pass`（拦截并返回退出码 `2`），总览与 `alpha` 直观亮出 `✓复核` / `⚡质疑` 徽章；单条路线红灯不连坐拦截其他并发路线。所有写入命令支持 `--by` 或环境变量 `EXPNOTE_ACTOR`。
5. **北极星支柱进度（`Milestone M#`）与 WILD 收敛熔断**：用 `expnote milestone` 钉住目标的核心能力支柱（`open → primitive → e2e → beaten`）与当前保持者 `Champion R#`，将“目标真进度”与微观反例 `S#` 及原始运行次数彻底分离；在 `WILD` 模式下连续冻存 `6` 个奇异标本未推进任何支柱时自动亮起 `CONVERGENCE_REQUIRED` 红灯，强制停止无尽横向组合并转入淘汰赛/收敛打榜。
6. **双 Agent 角色在 `wild` 模式下同步切档**：Architect 负责撞碎教条与暴力杂交；Skeptic 禁止因为「总分暂输 SOTA」枪毙新物种，专攻扒皮换皮乐高与查 NaN/泄漏/假信号；孵出真物种后切回 `normal` 多种子撞 SOTA。

## 4. 跨路线 / 跨目标火花与防假火花复活

- **随手接住跨路线/跨目标灵感**：在任意目标的节点 `F15` 发现某机制可能解开另一个已排除路线 `R3`（即使在不同目标里！）的死因时，执行 `expnote spark R3 --from F15 "原因"`（或在 `log` 时附 `--sparks R3`）。
- **凭新证据进入试用期复活**：`expnote decide R3 revive --from F15 --reason "..."`（默认批 `1` 轮 `S` 档试用预算，最多 `2` 轮）。
  - **试用期内禁止向下派生新 `flaw`**，只允许直接验证是否打破原死因。
  - 验证有效（`log R3 --effect support`）自动转正，火花标为 `verified`；失败（`refute` / `inconclusive`）触发红灯要求 `abandon`，自动标 `disproved` 熄灯留疤且**永久拦截同来源 `--from F15` 二次复活**。
  - 未复活前已证伪的误判火花可用 `expnote spark R3 --from F15 --dismiss "原因"` 熄灭。

## 5. 命令速查

```bash
# 全局视角 & 目标管理
expnote                                   # 绑定目录看本目标总览；未绑定目录看全局多目标指挥台
expnote status [--all] [--check] [--all-goals]
expnote goal [ls] [--all]                 # 列出全部目标与未归属灵感
expnote goal add "总目标" [--slug name] [--dir .] [--mode normal|wild] [--use]
expnote init "总目标" [--slug name] [--no-dir] ...   # 快捷建目标并默认绑定当前目录
expnote goal use <G#|slug|none>           # 设置/清除未绑定目录时的默认目标
expnote goal bind|unbind <G#|slug> [dir]  # 为目标增删绑定代码目录
expnote goal merge <源> --into <主> [--freeze-live]  # 合并同类目标及其路线、教训与目录
expnote goal archive|pause|reopen <G#|slug>
expnote goal edit <G#|slug> [--title "..."] [--slug name]

# 场景与随手灵感（任意目录直接可记）
expnote scene ["场景或随手灵感"] [--obs "..."] [--expect "..."] [--attach <slug>] [--all]
expnote scene <S#> [--attach <slug> | --detach <slug> | --emerge --by R# --evidence "..." | --retire | --reopen]

# 单轨全局正向武器库（跨目标直接复用）
expnote delta ["小武器名"] [--from R#] [--domain 领域] [--gain "..."] [--scope "..."] [--code "..."] [--proven] [--all]
expnote delta <D#|KEY> [--prove --domain ... --beats "..." --gain "..." --scope "..." --code "..." --key ALPHA-XXX] [--narrow --scope "..."] [--retire | --reopen]
expnote alpha [D#|KEY|领域]               # 查看所有 proven/narrowed 跨目标实证武器与源码入口

# 外部前沿论文寻迹与引文漫步（纯 Go 直连 arXiv + OpenAlex，自动标注已读防重）
expnote scout "关键词" [--cat q-bio.NC,cond-mat.dis-nn,nlin.AO] [--sort recent|relevance] [-n 8] [--hide-seen]
expnote scout <arxiv:...|doi:...|W...|C#>                        # 查看单篇论文摘要与引文数
expnote scout --refs <id|C#> [--sort cited|oldest|recent] [-n 10]   # 往回挖参考文献（原始机理）
expnote scout --cited <id|C#> [--sort cited|recent] [-n 10]         # 往前追施引文献（魔改/反驳）
expnote scout --related <id|C#> [-n 10]                             # 横向跳相关文献
expnote clue ["标题" --source <id> --mech "核心机制"] [--year 2026] [--field q-bio.NC] [--from C# --rel ref|cited_by|related] [--open|--all]
expnote clue <C#> [--attach <goal> | --detach <goal> | --dead --reason "..." | --used | --reopen]

# 多话题并发点子池、认领（含事前预期/工作区）、实时公告板、背靠背复核与路线/实验/决策
expnote [-g slug] idea "构想" [--novelty "..." --taboo "..."] [--hybrid "R1+R3"] [--clues C1] [--scenes S1] [--deltas D1] [--tag potential|interesting --why "..."] [--by 名称]
expnote claim <R#|F#> --by <名称> [--expect "跑前预期"] [--worktree "wt-r#"] [--note "验证目标"] [--breaks "..."] [--force]
expnote unclaim <R#|F#> [--by <名称>] [--force]
expnote post "短消息" [--kind warn|tip|directive|sync] [--ref R#,M#] [--pin] [--by 名称]
expnote post <B#> [--pin | --unpin | --resolve --note "说明" | --reopen]
expnote board [--all] [--kind warn|tip|directive|sync] [--limit N]
expnote verify <R#|F#|D#|M#> --verdict pass|challenge --by <名称> [--evidence "audit.md"] [--note "..."]  # 支持 --pass / --challenge
expnote [-g slug] route "构想" [--clues C1] [--scenes S1] [--deltas D1] [--novelty "..." --taboo "..."] [--hybrid "R1+R3"] [--breaks "..."] [--solves "..."] [--e2e "..."] [--ceiling "..."] [--expect "..."] [--worktree "..."] [--by 名称] [--candidate]
expnote [-g slug] mode [normal|wild]
expnote [-g slug] audit --invariants "..." --bottleneck "..." [--by codex]
expnote flaw "核心矛盾/攻关" --under <R#|F#> [--tag ... --why "..."] [--by 名称] [--no-focus]
expnote log <R#|F#> "实验与结果" --effect support|refute|inconclusive [--cost S|M|L] [--expect "显式补写预期"] [--by 名称] [--scenes S1] [--emerges S1] [--fails S6] [--pos "..."] [--neg "..."] [--sparks R#] [--resolve] [--quiet]
expnote tag <R#|F#> <potential|interesting|none> [--why "..."]
expnote spark <目标R#|F#> --from <来源R#|F#> "说明" [--dismiss]
expnote decide <R#|F#> <continue|switch|backtrack|freeze|abandon|revive> [--to <ID>] [--from <ID>] [--budget N --stop-if "..."] [--pos "..."] [--neg "..."] [--lesson "..."] [--reason "..."] [--by 名称]

# 北极星支柱进度（M# · 追踪离目标还差几步）
expnote milestone ["支柱名"] [--bar "过线标准"] [--stage open|primitive|e2e|beaten] [--champion R#] [--metric "..."] [--gap "..."]
expnote milestone <M#> [--stage ...] [--champion R#] [--metric "..."] [--gap "..."]

# 全局可视化闭环观测台（零外部依赖，实时读取 ~/.expnote/store.json）
expnote serve [--addr 127.0.0.1:8787] [-g slug]   # 本地只读驾驶舱（三栏闭环，每 3s 自动同步）
expnote export --html [output.html] [-g slug]     # 导出自包含单文件 HTML 快照

# 跨目标详情、搜索与旧数据迁移
expnote show <G#|slug|R#|F#|S#|D#|C#|M#|B#|KEY>
expnote search <关键词>
expnote import <old/.expnote.json> [--slug name] [--dir path]
expnote import --deltas-json <deltas.json>
```

## 6. 协作约定

- 退出码：`0` 正常、`1` 参数或读写错误、`2` 触发门禁（含并发认领冲突 `ALREADY_CLAIMED` 与背靠背自签拦截 `SELF_VERIFY_BLOCKED`）。
- 数据全部集中存储在 `~/.expnote/store.json`（内置 `flock` 排他锁 + 原子替换，支持多 Agent 跨目标与同目标多话题并发安全读写），不再污染任何代码仓库目录。可通过环境变量 `EXPNOTE_ACTOR` 自动填充 `--by`。
- **双 Agent 科研分工边界（防越修越细）**：将「架构跃迁（Architect）」与「冷面证伪（Skeptic）」解耦——审校方专注复算真假、抓反例与打一刀杀手测试并输出根因尸检，不顺手牵引多轮局部细化微调；统筹/架构方拿到尸检后在单路线 `4` 轮配额内直接做大颗粒度结构跃迁或 `freeze/abandon` 换范式，不顺着审计细项抠小数点。
