package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/liu-zhengdong/expnote/internal/scout"
	"github.com/liu-zhengdong/expnote/internal/store"
)

// newScoutClient can be overridden in tests to inject a mock HTTP server.
var newScoutClient = func() *scout.Client {
	return scout.NewClient()
}

func cmdClue(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("clue", flag.ContinueOnError)
	fs.SetOutput(stderr)
	source := fs.String("source", "", "外部来源标识（如 arxiv:2501.00663、doi:10.xxxx、openalex:W... 或 URL）")
	titleFlag := fs.String("title", "", "论文或外部资料标题")
	mech := fs.String("mech", "", "剥离包装后的核心机制/可借原语（录入可用线索必填）")
	field := fs.String("field", "", "学科/领域/arXiv 分类（如 q-bio.NC、cond-mat.dis-nn）")
	year := fs.Int("year", 0, "发表年份（如 2026）")
	from := fs.String("from", "", "顺藤摸瓜的父线索 ID（C#）或父来源 ID，记录“论文的论文”血缘")
	rel := fs.String("rel", "", "与父线索的引文关系: ref | cited_by | related | search")
	note := fs.String("note", "", "补充说明或 dead 排除原因")
	reason := fs.String("reason", "", "dead 排除原因（--note 的便捷别名）")
	attach := fs.String("attach", "", "将线索关联到目标 (G#|slug)")
	detach := fs.String("detach", "", "解除线索与目标的关联 (G#|slug)")
	by := fs.String("by", "", "侦察/录入者名称（省略时自动读 EXPNOTE_ACTOR）")
	dead := fs.Bool("dead", false, "标记为 dead（水文/不适用/已证伪，保留去重防重复读）")
	used := fs.Bool("used", false, "标记为已使用/已消化")
	reopen := fs.Bool("reopen", false, "将 used 或 dead 线索恢复为 open 待消化")
	openOnly := fs.Bool("open", false, "列表模式只看 open 待消化线索")
	all := fs.Bool("all", false, "列表模式包含已标 dead 的线索")
	quiet := fs.Bool("quiet", false, "修改后不自动附带打印总览")

	ordered := reorderArgs(args,
		map[string]bool{"dead": true, "used": true, "reopen": true, "open": true, "all": true, "quiet": true, "h": true, "help": true},
		map[string]bool{"source": true, "title": true, "mech": true, "field": true, "year": true, "from": true, "rel": true, "note": true, "reason": true, "attach": true, "detach": true, "by": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	pos := fs.Args()

	// No positional args and no mutation flags => list clues.
	if len(pos) == 0 && !visited["source"] && !visited["title"] && !visited["mech"] && !visited["field"] && !visited["year"] && !visited["from"] && !visited["rel"] && !visited["note"] && !visited["reason"] && !visited["attach"] && !visited["detach"] && !*dead && !*used && !*reopen {
		_, st, err := loadStoreReadOnly(gf)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		g, err := st.ResolveGoal(gf.goalRef, gf.forceGlobal, "", false)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		scopedID := ""
		if g != nil {
			scopedID = g.ID
		}
		RenderClueList(stdout, st, scopedID, *openOnly, *all)
		return ExitOK
	}

	stateActions := 0
	if *dead {
		stateActions++
	}
	if *used {
		stateActions++
	}
	if *reopen {
		stateActions++
	}
	if stateActions > 1 {
		fmt.Fprintln(stderr, "错误: --dead、--used 与 --reopen 不能同时使用")
		return ExitError
	}

	path, err := resolveStorePath(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	// Branch 1: Targeting an existing Clue ID (`expnote clue C1 ...`).
	if len(pos) > 0 && store.IsClueIDFormat(pos[0]) {
		clueID := pos[0]
		extraText := strings.TrimSpace(strings.Join(pos[1:], " "))

		if !visited["title"] && !visited["mech"] && !visited["field"] && !visited["year"] && !visited["note"] && !visited["reason"] && !visited["attach"] && !visited["detach"] && !*dead && !*used && !*reopen && extraText == "" {
			_, st, err := loadStoreReadOnly(gf)
			if err != nil {
				fmt.Fprintf(stderr, "错误: %v\n", err)
				return ExitError
			}
			c := st.FindClue(clueID)
			if c == nil {
				fmt.Fprintf(stderr, "错误: 未找到外部线索 %q\n", clueID)
				return ExitError
			}
			RenderClueDetail(stdout, st, c)
			return ExitOK
		}

		var msg string
		var targetGoal *store.Goal
		st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
			if visited["attach"] {
				c, g, aErr := st.AttachClue(clueID, *attach)
				if aErr != nil {
					return false, aErr
				}
				targetGoal = g
				msg = fmt.Sprintf("已将外部线索 %s 关联到目标 %s: %s", c.ID, st.GoalLabel(g.ID), c.Title)
				return true, nil
			}
			if visited["detach"] {
				c, g, dErr := st.DetachClue(clueID, *detach)
				if dErr != nil {
					return false, dErr
				}
				msg = fmt.Sprintf("已解除外部线索 %s 与目标 %s 的关联", c.ID, st.GoalLabel(g.ID))
				return true, nil
			}
			if *dead {
				r := firstNonEmpty(*reason, *note, extraText)
				c, dErr := st.MarkClueDead(clueID, r)
				if dErr != nil {
					return false, dErr
				}
				msg = fmt.Sprintf("× 已将外部线索 %s (%s) 标为 dead 防重: %s", c.ID, c.Source, c.Note)
				return true, nil
			}
			if *used {
				c, uErr := st.MarkClueUsed(clueID)
				if uErr != nil {
					return false, uErr
				}
				msg = fmt.Sprintf("✓ 已将外部线索 %s 标为已使用: %s", c.ID, c.Title)
				return true, nil
			}
			if *reopen {
				c, rErr := st.ReopenClue(clueID)
				if rErr != nil {
					return false, rErr
				}
				msg = fmt.Sprintf("已恢复外部线索 %s 为待消化 (open): %s", c.ID, c.Title)
				return true, nil
			}
			noteVal := *note
			setNote := visited["note"]
			if !setNote && visited["reason"] {
				noteVal = *reason
				setNote = true
			}
			c, uErr := st.UpdateClue(store.UpdateClueOptions{
				ID:           clueID,
				Title:        *titleFlag,
				Field:        *field,
				Year:         *year,
				Mechanism:    *mech,
				Note:         noteVal,
				SetTitle:     visited["title"],
				SetField:     visited["field"],
				SetYear:      visited["year"],
				SetMechanism: visited["mech"],
				SetNote:      setNote,
			})
			if uErr != nil {
				return false, uErr
			}
			msg = fmt.Sprintf("已更新外部线索 %s: %s", c.ID, c.Title)
			return true, nil
		})
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		fmt.Fprintln(stdout, msg)
		if !*quiet {
			if targetGoal != nil {
				fmt.Fprintln(stdout)
				RenderOverview(stdout, st.ViewForGoal(targetGoal))
			} else if g, _ := st.ResolveGoal(gf.goalRef, gf.forceGlobal, "", false); g != nil {
				fmt.Fprintln(stdout)
				RenderOverview(stdout, st.ViewForGoal(g))
			}
		}
		return ExitOK
	}

	// Branch 2: Creating a new Clue (`expnote clue "论文标题" --source arxiv:... --mech "..."`).
	if *used || *reopen || visited["detach"] {
		fmt.Fprintln(stderr, "用法: expnote clue <C#> --attach <goal> | --dead --reason \"...\" | --used | --reopen")
		return ExitError
	}
	title := strings.TrimSpace(strings.Join(pos, " "))
	if title == "" {
		title = strings.TrimSpace(*titleFlag)
	}
	if title == "" || strings.TrimSpace(*source) == "" {
		fmt.Fprintln(stderr, "用法: expnote clue \"论文/资料标题\" --source <arxiv:...|doi:...|url> --mech \"核心机制\" [--year 2026] [--field q-bio.NC] [--from C1 --rel ref|cited_by|related] [--by 名称]")
		fmt.Fprintln(stderr, "  或直接标废防重: expnote clue \"论文标题\" --source <arxiv:...> --dead --reason \"排除原因\"")
		return ExitError
	}

	actor := resolveActor(*by)
	noteVal := firstNonEmpty(*reason, *note)
	var c *store.Clue
	var resolvedGoal *store.Goal
	st, err := store.WithLock(path, func(st *store.Store) (bool, error) {
		var goalIDs []string
		if visited["attach"] {
			g := st.FindGoal(*attach)
			if g == nil {
				return false, fmt.Errorf("未找到目标 %q", *attach)
			}
			resolvedGoal = g
			goalIDs = append(goalIDs, g.ID)
		} else {
			g, rErr := st.ResolveGoal(gf.goalRef, gf.forceGlobal, "", false)
			if rErr != nil {
				return false, rErr
			}
			if g != nil {
				resolvedGoal = g
				goalIDs = append(goalIDs, g.ID)
			}
		}
		var aErr error
		c, aErr = st.AddClue(store.AddClueOptions{
			GoalIDs:   goalIDs,
			Source:    *source,
			Title:     title,
			Year:      *year,
			Field:     *field,
			Mechanism: *mech,
			FromClue:  *from,
			Relation:  *rel,
			Dead:      *dead,
			Note:      noteVal,
			By:        actor,
		})
		return aErr == nil, aErr
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	lineage := ""
	if c.FromClue != "" {
		lineage = fmt.Sprintf(" <- %s of %s", clueRelLabel(c.Relation), c.FromClue)
	}
	if c.Status == store.ClueDead {
		fmt.Fprintf(stdout, "× 已登记 dead 外部线索 %s (%s%s): %s | 原因: %s\n", c.ID, c.Source, lineage, c.Title, c.Note)
	} else if resolvedGoal != nil {
		fmt.Fprintf(stdout, "🔎 已收录外部线索 %s (%s | %s%s): %s\n", c.ID, st.GoalLabel(resolvedGoal.ID), c.Source, lineage, c.Title)
		if !*quiet {
			fmt.Fprintln(stdout)
			RenderOverview(stdout, st.ViewForGoal(resolvedGoal))
		}
	} else {
		fmt.Fprintf(stdout, "🔎 已收录全局外部线索 %s (%s%s): %s\n  (后续可用 expnote clue %s --attach <slug> 关联目标，或直接 idea --clues %s 孵化物种)\n",
			c.ID, c.Source, lineage, c.Title, c.ID, c.ID)
	}
	return ExitOK
}

func cmdScout(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("scout", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cat := fs.String("cat", "", "arXiv 学科分类（逗号分隔，如 q-bio.NC,cond-mat.dis-nn,nlin.AO）")
	refs := fs.String("refs", "", "往回挖某篇论文的参考文献（论文的论文）: <arxiv:...|doi:...|W...|C#>")
	cited := fs.String("cited", "", "往前追引用某篇论文的新文献（看谁魔改/反驳它）: <arxiv:...|doi:...|W...|C#>")
	related := fs.String("related", "", "横向跳某篇论文的相关文献: <arxiv:...|doi:...|W...|C#>")
	work := fs.String("work", "", "查看单篇论文完整摘要与引文数: <arxiv:...|doi:...|W...|C#>")
	sortBy := fs.String("sort", "", "排序方式: 搜索支持 recent|relevance；--refs 支持 cited|recent|oldest；--cited 支持 cited|recent")
	limit := fs.Int("n", 0, "返回条数上限（搜索默认 8，引文漫步默认 10）")
	limitAlias := fs.Int("limit", 0, "-n 的别名")
	hideSeen := fs.Bool("hide-seen", false, "隐藏本地线索池中已收录/已排除的论文")
	showAbstract := fs.Bool("abstract", false, "列表模式下附带显示更长摘要预览")

	ordered := reorderArgs(args,
		map[string]bool{"hide-seen": true, "abstract": true, "h": true, "help": true},
		map[string]bool{"cat": true, "refs": true, "cited": true, "related": true, "work": true, "sort": true, "n": true, "limit": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	pos := fs.Args()
	n := *limit
	if n <= 0 {
		n = *limitAlias
	}

	modeCount := 0
	if strings.TrimSpace(*refs) != "" {
		modeCount++
	}
	if strings.TrimSpace(*cited) != "" {
		modeCount++
	}
	if strings.TrimSpace(*related) != "" {
		modeCount++
	}
	if strings.TrimSpace(*work) != "" {
		modeCount++
	}
	if modeCount > 1 {
		fmt.Fprintln(stderr, "错误: --refs、--cited、--related 与 --work 每次只能选择一种查询模式")
		return ExitError
	}

	// Load store read-only for C# resolution and automatic dedup badges.
	_, st, err := loadStoreReadOnly(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	// Smart shorthand: `expnote scout C1` or `expnote scout 2501.00663` -> `--work`.
	workRef := strings.TrimSpace(*work)
	if modeCount == 0 && strings.TrimSpace(*cat) == "" && len(pos) == 1 && looksLikeWorkRef(pos[0]) {
		workRef = pos[0]
		pos = nil
		modeCount = 1
	}

	client := newScoutClient()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	resolveRef := func(raw string) (resolvedSource string, parentClueID string, err error) {
		trimmed := strings.TrimSpace(raw)
		if store.IsClueIDFormat(trimmed) {
			c := st.FindClue(trimmed)
			if c == nil {
				return "", "", fmt.Errorf("未找到外部线索 %q（可用 expnote clue 查看）", trimmed)
			}
			return c.Source, c.ID, nil
		}
		if existing := st.FindClueBySource(trimmed); existing != nil {
			return trimmed, existing.ID, nil
		}
		return trimmed, "", nil
	}

	switch {
	case workRef != "":
		src, clueID, rErr := resolveRef(workRef)
		if rErr != nil {
			fmt.Fprintf(stderr, "错误: %v\n", rErr)
			return ExitError
		}
		detail, err := client.ResolveWork(ctx, src)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		existing := st.FindClueMatchingSources(detail.Paper.Aliases()...)
		if existing == nil && clueID != "" {
			existing = st.FindClue(clueID)
		}
		RenderScoutWorkDetail(stdout, detail, existing)
		return ExitOK

	case strings.TrimSpace(*refs) != "":
		src, parentClueID, rErr := resolveRef(*refs)
		if rErr != nil {
			fmt.Fprintf(stderr, "错误: %v\n", rErr)
			return ExitError
		}
		sortMode := firstNonEmpty(*sortBy, "cited")
		if n <= 0 {
			n = 10
		}
		seed, papers, total, err := client.WalkRefs(ctx, src, sortMode, n)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		RenderScoutList(stdout, st, ScoutRenderSpec{
			Header:       fmt.Sprintf("SCOUT REFS (往回挖参考文献 | sort=%s | 显示 %d / 共 %d 篇)", sortMode, len(papers), total),
			Seed:         seed,
			ParentClueID: parentClueID,
			Relation:     store.ClueRelRef,
			Papers:       papers,
			HideSeen:     *hideSeen,
			ShowAbstract: *showAbstract,
		})
		return ExitOK

	case strings.TrimSpace(*cited) != "":
		src, parentClueID, rErr := resolveRef(*cited)
		if rErr != nil {
			fmt.Fprintf(stderr, "错误: %v\n", rErr)
			return ExitError
		}
		sortMode := firstNonEmpty(*sortBy, "cited")
		if n <= 0 {
			n = 10
		}
		seed, papers, total, err := client.WalkCitedBy(ctx, src, sortMode, n)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		RenderScoutList(stdout, st, ScoutRenderSpec{
			Header:       fmt.Sprintf("SCOUT CITED-BY (往前追施引文献 | sort=%s | 显示 %d / 共 %d 篇)", sortMode, len(papers), total),
			Seed:         seed,
			ParentClueID: parentClueID,
			Relation:     store.ClueRelCitedBy,
			Papers:       papers,
			HideSeen:     *hideSeen,
			ShowAbstract: *showAbstract,
		})
		return ExitOK

	case strings.TrimSpace(*related) != "":
		src, parentClueID, rErr := resolveRef(*related)
		if rErr != nil {
			fmt.Fprintf(stderr, "错误: %v\n", rErr)
			return ExitError
		}
		if n <= 0 {
			n = 10
		}
		seed, papers, total, err := client.WalkRelated(ctx, src, n)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		RenderScoutList(stdout, st, ScoutRenderSpec{
			Header:       fmt.Sprintf("SCOUT RELATED (横向跨题相关文献 | 显示 %d / 共 %d 篇)", len(papers), total),
			Seed:         seed,
			ParentClueID: parentClueID,
			Relation:     store.ClueRelRelated,
			Papers:       papers,
			HideSeen:     *hideSeen,
			ShowAbstract: *showAbstract,
		})
		return ExitOK

	default:
		query := strings.TrimSpace(strings.Join(pos, " "))
		var cats []string
		if strings.TrimSpace(*cat) != "" {
			cats = append(cats, *cat)
		}
		if query == "" && len(cats) == 0 {
			fmt.Fprintln(stderr, "用法:")
			fmt.Fprintln(stderr, "  expnote scout \"关键词\" [--cat q-bio.NC,cond-mat.dis-nn] [--sort recent|relevance] [-n 8]")
			fmt.Fprintln(stderr, "  expnote scout --cat q-bio.NC [-n 8]                     # 直扫某学科最新 arXiv 前沿")
			fmt.Fprintln(stderr, "  expnote scout <arxiv:...|doi:...|W...|C#>               # 查看单篇论文摘要与引文数")
			fmt.Fprintln(stderr, "  expnote scout --refs <id|C#> [--sort cited|recent|oldest] [-n 10]   # 往回挖参考文献")
			fmt.Fprintln(stderr, "  expnote scout --cited <id|C#> [--sort cited|recent] [-n 10]         # 往前追施引文献")
			fmt.Fprintln(stderr, "  expnote scout --related <id|C#> [-n 10]                             # 横向跳相关文献")
			return ExitError
		}
		sortMode := firstNonEmpty(*sortBy, "recent")
		if n <= 0 {
			n = 8
		}
		papers, err := client.SearchArXiv(ctx, query, cats, sortMode, n)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return ExitError
		}
		label := query
		if label == "" {
			label = "最新前沿"
		}
		if len(cats) > 0 {
			label += " | cat:" + strings.Join(cats, ",")
		}
		RenderScoutList(stdout, st, ScoutRenderSpec{
			Header:       fmt.Sprintf("SCOUT arXiv (%s | sort=%s | %d 篇)", label, sortMode, len(papers)),
			Relation:     store.ClueRelSearch,
			Papers:       papers,
			HideSeen:     *hideSeen,
			ShowAbstract: *showAbstract,
		})
		return ExitOK
	}
}

func looksLikeWorkRef(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	if store.IsClueIDFormat(s) {
		return true
	}
	norm := store.NormalizeClueSource(s)
	return strings.HasPrefix(norm, "arxiv:") || strings.HasPrefix(norm, "doi:") || strings.HasPrefix(norm, "openalex:")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
