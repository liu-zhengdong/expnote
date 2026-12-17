# expnote

放在实验旁边的科研总览笔记本 CLI（纯 Go 零外部依赖，单文件 `.expnote.json` 存储，不介入实验执行流程）。

## 核心定位

- **像 `test` / `git status` 一样随时跑一眼**：一屏展示研究总目标、当前所在前提链、所有主假设与下挂前提、标注的「高潜力 / 有趣」方向（含理由与搁置轮数）以及结构告警。
- **有脾气的轻门禁（只管笔记本记账，不碰训练脚本）**：
  - 区分「并列实验轮次」与「未解决必要前提链（`requires`）」；只限制未解决前提深度（默认 `3`），不限同一假设下的实验次数。
  - 未解决前提链超深、或同一分支连续无进展达阈值（默认 `3`）时，笔记本拒绝继续向下派生或追加记录（返回退出码 `2` 并直接吐出全局总览），要求先执行 `decide` 显式表态。
  - 红灯或满深度期间直接往主目标挂新假设时，自动保留原焦点来源并要求 `--impact` 写清如何改变主目标判断，防止换名重挂逃逸。

## 构建与安装

```bash
go build -o ~/.local/bin/expnote ./cmd/expnote
```

## 快速上手

```bash
# 1. 初始化笔记本（默认 max-depth=3, max-stall=3）
expnote init "验证新架构在同等算力下是否优于基线"

# 2. 添加主假设与高潜力/有趣方向
expnote add "新结构有效"
expnote add "数据配比比结构更关键" --tag potential --why "廉价对照即可先证伪主路径" --no-focus
expnote add "残差缩放引发梯度尖峰" --tag interesting --why "loss 曲线出现异常双峰" --no-focus

# 3. 挂载必要前提（只有 --under 增加前提深度）
expnote add "先解决训练不稳定" --under H1
expnote add "修改初始化方案" --under P1
expnote add "排查算子数值误差" --under P2

# 4. 记录实验证据（跑完顺带吐出全局总览；--verify 才会把前提标为已验证从而释放深度）
expnote log P3 "切换 fp32 仍有 NaN" --effect inconclusive

# 5. 触发红灯或满深度时的显式表态出口
expnote decide P3 continue --budget 2 --stop-if "两轮内仍不收敛就停" --reason "先测最后一组梯度裁剪"
expnote decide P3 pivot --to H2 --reason "先花 10 分钟跑廉价数据配比对照"
expnote decide P3 backtrack --to P1 --reason "退回上层直接换归一化"
expnote decide P3 close --reason "排除算子数值问题"

# 6. 随时一屏总览（默认折叠已关闭分支子树，--all 可展开） / 查看单节点详情
expnote
expnote status --all
expnote status --check
expnote show P3
```

## 退出码

- `0`：正常
- `1`：参数或 I/O 错误
- `2`：触发笔记本轻门禁（超深、待表态、红灯期缺 `--impact` 或 `status --check` 存在严重告警）
