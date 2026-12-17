# expnote

放在实验旁边的科研路线总览笔记本 CLI（纯 Go 零外部依赖，单文件 `.expnote.json` 存储，不介入实验执行流程）。

## 核心心智模型：`Goal -> Route -> Flaw -> Lesson`

科研攻关大目标时，不是平铺一堆零散小假设，而是沿技术路线螺旋演化：
1. **Route (`R1`, `R2`...)**：立一条冲着总目标去的完整技术路线（注明绕开什么旧死结 `--solves`、如何端到端接回总目标 `--e2e`；未填 `--e2e` 时自动标为 `雏形·未接端到端`）。
2. **Flaw (`F1`, `F2`...)**：记录当前路线暴露的核心矛盾，或攻关该矛盾时引出的下层子矛盾（补丁链）。
3. **Lesson**：当一条路线修不通被 `abandon` 排除时，必须写明 `--lesson` 死因教训，永久留在总览顶部 `[EXCLUDED ROUTES & LESSONS]`（并默认折叠其历史子矛盾），防止重复踩坑。
4. **轻门禁（只管笔记本记账，不碰训练脚本）**：
   - 限制单条路线上的未解决矛盾/补丁深度（默认 `3`），以及 **`0->1` 期单条路线的累计探索轮次硬上限（默认 `4` 轮）**。
   - 触及单路线硬上限且尚未通过无卡顿 `M/L` 档端到端突破时，**剥夺自批 `continue` 续命权**（返回退出码 `2`），强制执行 `decide R# freeze --lesson "实测战绩与架构天花板"` 封存为 `[BASELINES]` 赛马对照基线（或 `abandon` 排除），再立结构机制根本不同的新路线同台赛马。
   - 红灯、满深度或触顶期间另开活跃路线必须通过 `--solves` 说明如何绕开旧路线死结或架构天花板，并建议通过 `--ceiling` 自检新路线的结构上限。
5. **预算引导（Meta Method）**：
   - `log` 支持可选成本档位 `--cost S|M|L`（默认 `S`：快速探针；`M`：中等开发验证；`L`：长程/重算力正式卷），总览自动汇总各路线投入（如 `2S+1M+1L`）。
   - 自动根据客观事实判断所处阶段（`0->1 找范式期` / `1->10 突破放大期` / `撞墙复审期`），并在总览底部输出 `[BUDGET HINT]`：优先打廉价杀手测试、当前分支收益递减时提醒拨 1 次 `S` 档预算给 `0投入` 的 `★高潜力` 路线验货、对未接端到端的雏形路线警示越级 `L` 档投入。
6. **跨路线火花与防假火花复活（`spark` + `revive`）**：
   - 在研究新路线 `R6` 时若灵光一闪觉得某发现能解开已排除路线 `R3` 的死因，用 `expnote spark R3 --from F9 "..."`（或 `log --sparks R3`）随手钉住火花，不打断当前主线，总览里 `R3` 死因下自动点亮 `💡 跨路火花`。
   - 用 `expnote decide R3 revive --from F9 --reason "..."` 凭新证据复活进入**试用期**（默认只批 `1` 轮 `S` 档预算，且**试用期内禁止向下派生新 `flaw` 打补丁**）：
     - 验证有效（`log R3 --effect support`）→ 自动转正，火花标为 `verified`；
     - 假火花失败（`log R3 --effect refute/inconclusive`）→ 立刻亮红灯要求 `abandon`，自动把该火花标为 `disproved` 熄灯留疤，且**永久拦截用同一来源 `--from F9` 二次诈尸**。
7. **跨项目私有实证增量推送（`[TEAM ALPHA]` + `expnote alpha`）**：
   - 自动只读读取猫咖公共库 `proven_deltas` 表中经受控实验打败公开强基线的团队自研增量（`active`/`narrowed`），在 `init`、`route`、门禁拦截以及 `0->1` / `撞墙复审期` 自动推送到总览底部；进入 `1->10` 突破期自动收起避免干扰。
   - 运行 `expnote alpha [delta_key]` 随时查看完整增益、诚实边界与源码复用入口。

## 构建与安装

```bash
go build -o ~/.local/bin/expnote ./cmd/expnote
```

## 快速上手

```bash
# 1. 初始化笔记本（默认 max-depth=3, max-stall=3）
expnote init "具备自主生长、知识压缩、结构复用与持续学习的世界模型"

# 2. 立一条冲着总目标的技术路线
expnote route "Transformer + 上下文学习" --e2e "在连续多世界流中直接评估陌生任务交互步数"

# 3. 路线撞出核心矛盾 -> 深入攻关（只有 flaw --under 增加补丁深度）
expnote flaw "上下文清空后记忆消失、推理期权重不可变" --under R1
expnote flaw "外挂检索记忆库造成长程干扰" --under F1

# 4. 记录实验证据（--cost S|M|L 默认 S；--resolve 才会把矛盾标为已解决从而释放深度）
expnote log F2 "压缩索引后仍出现近邻检索碰撞" --effect refute --cost S

# 5. 修不动时承认本质死结、沉淀教训并切去新路线
expnote decide R1 abandon --lesson "推理期权重固化，外挂检索越补越重"
expnote route "推理期可变权重的端到端在线学习器" --solves "绕开 R1 推理期权重不可变" --e2e "直接测 1->100 陌生任务交互递减曲线"

# 6. 随时一屏总览（默认折叠已排除路线子树，--all 展开）
expnote
expnote status --all
expnote status --check
expnote show R1
```

## 退出码

- `0`：正常
- `1`：参数或 I/O 错误
- `2`：触发笔记本轻门禁（补丁链超深、连续无进展待表态、红灯期换路线缺 `--solves`，或 `status --check` 存在严重告警）
