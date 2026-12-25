package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/liu-zhengdong/expnote/internal/web"
)

func cmdExport(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	fs.SetOutput(stderr)
	htmlFlag := fs.Bool("html", true, "导出为自包含单文件 HTML 科研闭环全局台（默认开启）")
	outFlag := fs.String("out", "", "输出文件路径（也可用 -o 或位置参数；传 - 输出到 stdout）")
	outShort := fs.String("o", "", "--out 的简写")

	ordered := reorderArgs(args,
		map[string]bool{"html": true, "h": true, "help": true},
		map[string]bool{"out": true, "o": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}
	if !*htmlFlag {
		fmt.Fprintln(stderr, "错误: 目前仅支持 --html 静态全局台导出")
		return ExitError
	}

	_, st, err := loadStoreReadOnly(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	focusRef := gf.goalRef
	if focusRef == "" && !gf.forceGlobal {
		if g, _ := st.ResolveGoal("", false, "", false); g != nil {
			focusRef = g.ID
		}
	}

	htmlBytes, err := web.RenderHTML(st, focusRef, false)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	outPath := strings.TrimSpace(*outFlag)
	if outPath == "" {
		outPath = strings.TrimSpace(*outShort)
	}
	if outPath == "" && len(fs.Args()) > 0 {
		outPath = strings.TrimSpace(fs.Args()[0])
	}
	if outPath == "-" {
		_, _ = stdout.Write(htmlBytes)
		return ExitOK
	}
	if outPath == "" {
		name := "expnote-dashboard.html"
		if focusRef != "" {
			if g := st.FindGoal(focusRef); g != nil && g.Slug != "" {
				name = fmt.Sprintf("expnote-%s.html", g.Slug)
			}
		}
		outPath = name
	}

	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintf(stderr, "错误: 创建输出目录失败: %v\n", err)
			return ExitError
		}
	}
	if err := os.WriteFile(outPath, htmlBytes, 0o644); err != nil {
		fmt.Fprintf(stderr, "错误: 写入 HTML 失败: %v\n", err)
		return ExitError
	}

	absPath, _ := filepath.Abs(outPath)
	if absPath == "" {
		absPath = outPath
	}
	fmt.Fprintf(stdout, "已导出科研闭环全局台 -> %s (%d bytes)\n", compactHomePath(absPath), len(htmlBytes))
	return ExitOK
}

func cmdServe(gf globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", "127.0.0.1:8787", "监听地址（默认 127.0.0.1:8787）")

	ordered := reorderArgs(args,
		map[string]bool{"h": true, "help": true},
		map[string]bool{"addr": true},
	)
	if err := fs.Parse(ordered); err != nil {
		return ExitError
	}

	path, st, err := loadStoreReadOnly(gf)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return ExitError
	}

	focusRef := gf.goalRef
	if focusRef == "" && !gf.forceGlobal {
		if g, _ := st.ResolveGoal("", false, "", false); g != nil {
			focusRef = g.ID
		}
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Fprintf(stderr, "错误: 无法监听 %s: %v\n", *addr, err)
		return ExitError
	}

	srv := &http.Server{
		Handler:           web.NewHandler(path, focusRef),
		ReadHeaderTimeout: 5 * time.Second,
	}

	url := "http://" + ln.Addr().String()
	fmt.Fprintf(stdout, "expnote 科研闭环驾驶舱已启动 -> %s\n", url)
	fmt.Fprintf(stdout, "  数据源: %s（只读，前端每 3s 自动检测更新）\n", compactHomePath(path))
	fmt.Fprintln(stdout, "  按 Ctrl+C 停止服务")

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()

	select {
	case <-sigCh:
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		fmt.Fprintln(stdout, "\n已停止 expnote serve")
		return ExitOK
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(stderr, "错误: 服务异常退出: %v\n", err)
			return ExitError
		}
		return ExitOK
	}
}
