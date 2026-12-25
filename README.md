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
5. **多话题并发协作与背靠背审校阻尼（`idea` + `claim` / `unclaim` + `verify`）**：
   - 同一研究目标支持多个独立会话并行推进：发散会话并发用 `expnote idea "..."`（等价 `route --candidate`）往 `[IDEA POOL]` 投喂新物种/备选构想；实验会话用 `expnote claim <R#> --by <名称> [--note "..."]` 在 `flock` 锁内原子认领进入 `[IN FLIGHT]`（已被他人领走返回退出码 `2` 防撞车）。
   - **背靠背独立复核与统一信任边界（`expnote verify`）**：严格区分「自报层」（`route / idea / log / flaw / scene / clue / delta(active)`，执行者零摩擦记录，永不解除门禁或归零时钟）与「背书层」（解锁 4 轮上限、路线 `--resolve`、支柱 `milestone` 升阶/封王、淘汰 Champion 归零时钟、`delta --prove` 升格 SOTA、以及 `audit` 解锁 `PHASE_LOCKED` 统一须经独立第三方 `verify --pass` 或显式 `--by human` 拍板，`decide G# resume` 仅限 `--by human`）；对 `R#` / `F#` / `D#` / `M#` 复核均必填 `--evidence` 或 `--note`，硬拦截自签与匿名绕过（退出码 `2`）；已封存 `baseline` 离线尸检硬封顶 `1` 轮（`POSTMORTEM_CAP_REACHED`）。
   - 单条路线的触顶/连败/深度红灯仅阻塞自身支线，不连坐拦截其他并发路线或新点子；所有命令支持 `--by` 或环境变量 `EXPNOTE_ACTOR` 记录参与者。
6. **四项动力学防死胡同硬势场与三阶破框**：
   - **有限生态位守恒**：活标本/基线设上限（`WILD=3` / `NORMAL=5`），满额后 `decide R# freeze` 必须显式 `--evict <旧R#>` 淘汰换代，消灭无代价标本堆积。
   - **机制盆地排斥势（`--family`）+ 全模式三阶破框**：`WILD` 立路线/点子强制填写 `--family <盆地>`，同族连续未破局（`WILD=2` / `NORMAL=3`）自动升温锁定（`FAMILY_EXHAUSTED`）；连续封闭 `3` 条路线未破局在 `NORMAL` 与 `WILD` 均触发三阶破框审计（`expnote audit` + `--breaks`）。
   - **停滞熵时钟（`stall_clock`）与强制相变锁死（`PHASE_LOCKED`）**：只有支柱推进、`Champion` 换代或路线 `resolve` 归零时钟；目标级离线排查/预审通过 `expnote log <G#|slug> "..."` 记账防账外空转；时钟触顶 `4/4` 强制锁死，仅开放 `audit` / `mode normal` / 人类 `decide G# resume` 三条出口。
   - 严守 CLI 参数安全：未知 `--flag` 直接报错退出码 `1`，绝不静默吞进标题。
7. **跨路线 / 跨目标火花与防假火花复活（`spark` + `revive`）**：
   - `expnote spark R3 --from F15 "..."` 支持同一目标内或**跨目标**挂灵感火花；`decide R3 revive --from F15` 进入 `1` 轮 `S` 档试用期（禁止向下派生 `flaw`），失败则熄灯标 `disproved` 并永久拦截同来源二次复活。
8. **癫狂跨学科探索模式（`expnote mode wild`）、北极星支柱与收敛熔断**：
   - 按目标独立切换 `normal` / `wild`：`wild` 对活跃路线与 `[IDEA POOL]` 点子池均强制 `--novelty` + `--taboo`（可选 `--hybrid`、`--targets M#`）防乐高水货，单物种压至 `2` 轮 S 档闪电验活，活且怪则 `freeze` 收进 `🧬` 奇异标本库。
   - **北极星支柱进度（`Milestone M#`）与 WILD 收敛熔断**：用 `expnote milestone` 显式追踪目标核心能力支柱的真实阶位（`open → primitive → e2e → beaten`）与当前保持者（`Champion R#`），和微观反例 `Scene S#` 彻底分层；在 `WILD` 模式下若连续冻存 `6` 个新奇异标本未推进任何支柱，自动亮起 `CONVERGENCE_REQUIRED` 熔断红灯强制停发散、做淘汰收敛或切回 `normal` 打榜。
   - **统一原料池心智**：外部论文线索 `C#` 与自研拆出武器 `D#` 属于同一套可自由混搭的原料池，不再割裂为“纯自研”与“外源论文”两座孤岛；`freeze` 奇异标本时若未拆出 `D#` 会温和提醒沉淀回流，总览并在出现零跨界融合或未拆标本堆积时亮灯提醒。
   - **正向 / 反向结构化证据**：`log` 与 `decide freeze|abandon` 在兼容 `--lesson` 的基础上支持 `--pos`（正向实证收获）、`--neg`（反向短板/失效边界/死因）、对称的场景翻车标记 `--fails S#`（与 `--emerges S#` 对应）及 `--advances M#`。
   - **纯 Go 外部论文寻迹（`expnote scout`）与线索池（`C#`）**：零第三方依赖直连 arXiv Atom API 与 OpenAlex 引文图（支持可选 `OPENALEX_API_KEY`），一键扫跨学科前沿并沿 `--refs` / `--cited` / `--related` 顺藤摸瓜挖「论文的论文」；`expnote clue` 沉淀核心机制并自动去重防重。
9. **内嵌零依赖科研闭环全局观测台（`expnote serve` / `expnote export --html`）**：
   - 纯 Go `//go:embed` 内嵌单文件三栏闭环全局台（左：论文 `C#` × 自研武器 `D#` 统一原料池 ｜ 中：统一方案流 `R#` + 行内四态考场微阵 + 1-hop 清晰流向 ｜ 右：现实考场反筛 + 正向/反向证据双面镜与双方案杂交对照）。
   - `expnote serve [--addr 127.0.0.1:8787]` 启动本地只读驾驶舱（每 3 秒静默轮询 `~/.expnote/store.json` 自动刷新）；`expnote export --html [path]` 导出自包含单文件 HTML 快照（离线可用或直接发布分享）。
10. **跨目标检索与旧笔记本无损迁移**：
   - `expnote search <关键词>` 一键跨全部目标搜索路线、死因教训、场景、武器和外部论文线索。
   - `expnote import <old/.expnote.json>` 无损导入旧版单项目笔记本（自动重映射全套 ID 并绑定目录）；`expnote import --deltas-json <file.json>` 幂等导入外部 JSON 实证武器列表。

## 构建与安装

```bash
go install github.com/liu-zhengdong/expnote/cmd/expnote@latest
# 或本地源码编译：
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

# 5. 多话题并发：发散投喂点子池（必填 --family 盆地）、原子认领、背靠背复核与离线诊断记账
expnote -g live-mind idea "耗散晶格场" --family dissipative-lattice --novelty "负自由能耗散沉淀慢吸引子" --taboo "禁用外层AdamW" --clues C1 --by cat-a
expnote claim R1 --by cat-b --note "S档2轮验活"
expnote verify R1 --pass --by codex --evidence "results/audit.md" --note "3种子复现一致"
expnote verify R2 --kill --same-family R1 --by codex --note "同骨架换皮，锁定盆地"
expnote log live-mind "离线快照拆因摘要" --by cat-b     # 目标级离线诊断，纳入停滞熵时钟
expnote decide R3 freeze --evict R1 --lesson "长流胜过 R1"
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

# 9. 全局检索、可视化观测台与详情
expnote search "正交"
expnote serve --addr 127.0.0.1:8787       # 本地只读实时驾驶舱（每 3s 自动刷新）
expnote export --html dashboard.html      # 导出自包含单文件 HTML 快照
expnote alpha
expnote show R1
expnote show C1
expnote show S1
expnote show D1
```

## 退出码

- `0`：正常
- `1`：参数或 I/O 错误
- `2`：触发笔记本轻门禁（补丁链超深 / 连续无进展待表态 / 路线触顶 / 三阶破框 / WILD 防乐高 / 并发认领冲突 / 背靠背自签 pass 拦截 / `status --check` 存在严重告警）
