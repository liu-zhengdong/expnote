# expnote

放在实验旁边的科研路线总览笔记本 CLI（纯 Go 零外部依赖，单文件 `.expnote.json` 存储，不介入实验执行流程）。

## 核心心智模型：`Goal -> Route -> Flaw -> Lesson`

科研攻关大目标时，不是平铺一堆零散小假设，而是沿技术路线螺旋演化：
1. **Route (`R1`, `R2`...)**：立一条冲着总目标去的完整技术路线（注明绕开什么旧死结 `--solves`、如何端到端接回总目标 `--e2e`；未填 `--e2e` 时自动标为 `雏形·未接端到端`）。
2. **Flaw (`F1`, `F2`...)**：记录当前路线暴露的核心矛盾，或攻关该矛盾时引出的下层子矛盾（补丁链）。
3. **Lesson**：当一条路线修不通被 `abandon` 排除时，必须写明 `--lesson` 死因教训，永久留在总览顶部 `[EXCLUDED ROUTES & LESSONS]`（并默认折叠其历史子矛盾），防止重复踩坑。
4. **轻门禁（只管笔记本记账，不碰训练脚本）**：
   - 限制单条路线上的未解决矛盾/补丁深度（默认 `3`），不限直接对着总目标跑端到端验证的次数。
   - 试图打第 4 层补丁、或同节点连续 `3` 次实验无进展时，笔记本拦截并返回退出码 `2` + 打印全图，要求执行 `decide`（`continue` 小步续期 / `switch` 切备选路线 / `backtrack` 退回上层 / `abandon` 沉淀死因排除）。
   - 红灯或满深度期间直接另开活跃路线必须通过 `--solves` 说明如何绕开当前死结，防换马甲逃逸。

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

# 4. 记录实验证据（--resolve 才会把矛盾标为已解决从而释放深度）
expnote log F2 "压缩索引后仍出现近邻检索碰撞" --effect refute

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
