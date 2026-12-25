package cli

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liu-zhengdong/expnote/internal/scout"
)

func TestCLIScoutClueAndWildExternalEntropyWorkflow(t *testing.T) {
	arxivSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/atom+xml")
		_, _ = w.Write([]byte(`<?xml version='1.0' encoding='UTF-8'?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:arxiv="http://arxiv.org/schemas/atom">
  <entry>
    <id>http://arxiv.org/abs/2612.16764v1</id>
    <title>Memory Formation in Adaptive Mechanical Networks</title>
    <summary>Nonlinear bistable mechanical neurons with memristive synapses organize structured memory manifolds.</summary>
    <published>2026-12-10T13:39:36Z</published>
    <arxiv:primary_category term="q-bio.NC"/>
    <author><name>Alice Mech</name></author>
  </entry>
  <entry>
    <id>http://arxiv.org/abs/2612.99999v1</id>
    <title>Another Wrapper Around Transformer</title>
    <summary>Incremental tuning of attention heads.</summary>
    <published>2026-12-11T10:00:00Z</published>
    <arxiv:primary_category term="cs.LG"/>
    <author><name>Bob Wrapper</name></author>
  </entry>
</feed>`))
	}))
	defer arxivSrv.Close()

	oaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/works/https://doi.org/10.48550/arXiv.2612.16764"):
			_, _ = w.Write([]byte(`{
				"id":"https://openalex.org/W7250361538",
				"doi":"https://doi.org/10.48550/arXiv.2612.16764",
				"title":"Memory Formation in Adaptive Mechanical Networks",
				"publication_year":2026,
				"cited_by_count":3,
				"primary_topic":{"display_name":"Adaptive Dynamical Systems"},
				"referenced_works":["https://openalex.org/W1998019010"],
				"related_works":["https://openalex.org/W2951273949"],
				"abstract_inverted_index":{"Adaptive":[0],"mechanical":[1],"memory":[2]}
			}`))
		case r.URL.Path == "/works" && strings.Contains(r.URL.Query().Get("filter"), "openalex:W1998019010"):
			_, _ = w.Write([]byte(`{"results":[{
				"id":"https://openalex.org/W1998019010",
				"doi":"https://doi.org/10.1038/nn.2005",
				"title":"Cascade Models of Synaptic Plasticity",
				"publication_year":2005,
				"cited_by_count":1520,
				"primary_topic":{"display_name":"Synaptic Plasticity"}
			}]}`))
		case r.URL.Path == "/works" && strings.Contains(r.URL.Query().Get("filter"), "cites:W7250361538"):
			_, _ = w.Write([]byte(`{"meta":{"count":1},"results":[{
				"id":"https://openalex.org/W8888888888",
				"doi":"https://doi.org/10.48550/arXiv.2612.55555",
				"title":"Critique of Mechanical Memory Capacity",
				"publication_year":2026,
				"cited_by_count":2
			}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer oaSrv.Close()

	origFactory := newScoutClient
	newScoutClient = func() *scout.Client {
		return &scout.Client{
			ArXivBaseURL:    arxivSrv.URL,
			OpenAlexBaseURL: oaSrv.URL,
			HTTPClient:      oaSrv.Client(),
		}
	}
	defer func() { newScoutClient = origFactory }()

	tmp := t.TempDir()
	storePath := filepath.Join(tmp, "store.json")

	if code, _, errOut := runCLI(t, storePath, "goal", "add", "原生神经动力学", "--slug", "live-mind", "--mode", "wild"); code != ExitOK {
		t.Fatalf("goal add failed (%d): %s", code, errOut)
	}

	// 1. Empty clue pool in WILD overview prompts user to scout external papers.
	code, out, errOut := runCLI(t, storePath, "-g", "live-mind", "status")
	if code != ExitOK || !strings.Contains(out, "外部线索池当前为空") {
		t.Fatalf("expected empty clue hint in wild overview, got code=%d out=%s err=%s", code, out, errOut)
	}

	// 2. Scout arXiv papers.
	code, out, errOut = runCLI(t, storePath, "scout", "memristive", "--cat", "q-bio.NC")
	if code != ExitOK || !strings.Contains(out, "arxiv:2612.16764") || !strings.Contains(out, "Memory Formation in Adaptive Mechanical Networks") {
		t.Fatalf("scout search failed (%d): out=%s err=%s", code, out, errOut)
	}

	// 3. Save C1 (open clue) and C2 (dead dedup clue).
	code, out, errOut = runCLI(t, storePath, "-g", "live-mind", "clue", "Memory Formation in Adaptive Mechanical Networks",
		"--source", "arxiv:2612.16764", "--year", "2026", "--field", "q-bio.NC",
		"--mech", "非线性双稳态机械神经元通过忆阻突触形成正交记忆流形", "--by", "scout-cat", "--quiet")
	if code != ExitOK || !strings.Contains(out, "已收录外部线索 C1") {
		t.Fatalf("clue add C1 failed (%d): out=%s err=%s", code, out, errOut)
	}
	code, out, errOut = runCLI(t, storePath, "-g", "live-mind", "clue", "Another Wrapper Around Transformer",
		"--source", "2612.99999v1", "--dead", "--reason", "纯Attention调参换皮")
	if code != ExitOK || !strings.Contains(out, "dead 外部线索 C2") {
		t.Fatalf("clue dead C2 failed (%d): out=%s err=%s", code, out, errOut)
	}

	// 4. Re-running scout shows automatic dedup badges; --hide-seen filters both.
	code, out, errOut = runCLI(t, storePath, "scout", "memristive", "--cat", "q-bio.NC")
	if code != ExitOK || !strings.Contains(out, "[🔎已收录 C1]") || !strings.Contains(out, "[×已排除 C2") {
		t.Fatalf("expected dedup badges in scout output, got code=%d out=%s err=%s", code, out, errOut)
	}
	code, out, errOut = runCLI(t, storePath, "scout", "memristive", "--cat", "q-bio.NC", "--hide-seen")
	if code != ExitOK || !strings.Contains(out, "已被 --hide-seen 过滤") {
		t.Fatalf("expected --hide-seen to filter all seen papers, got code=%d out=%s err=%s", code, out, errOut)
	}

	// 5. Shorthand `expnote scout C1` resolves work detail & abstract.
	code, out, errOut = runCLI(t, storePath, "scout", "C1")
	if code != ExitOK || !strings.Contains(out, "Adaptive mechanical memory") || !strings.Contains(out, "本地记录: C1 [open]") {
		t.Fatalf("scout C1 work detail failed (%d): out=%s err=%s", code, out, errOut)
	}

	// 6. Citation walk: `expnote scout --refs C1` walks "paper of a paper" & prints `--from C1 --rel ref`.
	code, out, errOut = runCLI(t, storePath, "scout", "--refs", "C1", "--sort", "oldest")
	if code != ExitOK || !strings.Contains(out, "Cascade Models of Synaptic Plasticity") || !strings.Contains(out, "--from C1 --rel ref") {
		t.Fatalf("scout --refs C1 failed (%d): out=%s err=%s", code, out, errOut)
	}

	// 7. Forward citation walk: `expnote scout --cited C1`.
	code, out, errOut = runCLI(t, storePath, "scout", "--cited", "C1")
	if code != ExitOK || !strings.Contains(out, "Critique of Mechanical Memory Capacity") || !strings.Contains(out, "--from C1 --rel cited_by") {
		t.Fatalf("scout --cited C1 failed (%d): out=%s err=%s", code, out, errOut)
	}

	// 8. Save walked child clue C3 (`--from C1 --rel ref`), verify `show C1` displays lineage.
	code, out, errOut = runCLI(t, storePath, "-g", "live-mind", "clue", "Cascade Models of Synaptic Plasticity",
		"--source", "doi:10.1038/nn.2005", "--year", "2005", "--field", "Neuroscience",
		"--mech", "多级隐态级联实现幂律慢遗忘", "--from", "C1", "--rel", "ref", "--quiet")
	if code != ExitOK || !strings.Contains(out, "C3") || !strings.Contains(out, "<- ref of C1") {
		t.Fatalf("clue add child C3 failed (%d): out=%s err=%s", code, out, errOut)
	}
	code, out, errOut = runCLI(t, storePath, "show", "C1")
	if code != ExitOK || !strings.Contains(out, "CITATION WALK CHILDREN") || !strings.Contains(out, "C3") {
		t.Fatalf("show C1 lineage failed (%d): out=%s err=%s", code, out, errOut)
	}

	// 9. WILD overview surfaces [WILD PROVOCATION] with external fireseed + [EXTERNAL CLUES].
	code, out, errOut = runCLI(t, storePath, "-g", "live-mind", "status")
	if code != ExitOK || !strings.Contains(out, "🔎 外部火种") || !strings.Contains(out, "[EXTERNAL CLUES") {
		t.Fatalf("expected wild overview to show external clue fireseed & section, got:\n%s\nerr:%s", out, errOut)
	}

	// 10. Link C3 to a new wild idea -> renders `↳ 外部线索: C3`, flips C3 to used.
	code, out, errOut = runCLI(t, storePath, "-g", "live-mind", "idea", "级联机械忆阻突触",
		"--family", "mech-cascade", "--novelty", "双稳态力学势能耦合多级隐态级联衰减", "--taboo", "禁用外层AdamW", "--clues", "C3")
	if code != ExitOK || !strings.Contains(out, "↳ 外部线索: C3") {
		t.Fatalf("idea --clues C3 failed (%d): out=%s err=%s", code, out, errOut)
	}
	code, out, _ = runCLI(t, storePath, "show", "C3")
	if code != ExitOK || !strings.Contains(out, "已激发:R1") {
		t.Fatalf("expected show C3 to list inspired route R1, got:\n%s", out)
	}
}
