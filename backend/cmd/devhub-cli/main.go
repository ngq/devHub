package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type cliConfig struct {
	Server string `json:"server"`
	Token  string `json:"token"`
}

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".devhub", "config.json")
}

func loadConfig() cliConfig {
	var cfg cliConfig
	if data, err := os.ReadFile(configPath()); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	if env := strings.TrimSpace(os.Getenv("DEVHUB_SERVER")); env != "" {
		cfg.Server = env
	}
	if env := strings.TrimSpace(os.Getenv("DEVHUB_PAT")); env != "" {
		cfg.Token = env
	}
	cfg.Server = strings.TrimRight(cfg.Server, "/")
	return cfg
}

func saveConfig(cfg cliConfig) error {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}

func callMCPTool(cfg cliConfig, toolName string, args map[string]any) (string, error) {
	if cfg.Server == "" || cfg.Token == "" {
		return "", fmt.Errorf("未配置中心地址或 PAT 令牌，请先运行: devhub-cli login --server <URL> --token <dh_pat_...>")
	}
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      toolName,
			"arguments": args,
		},
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, cfg.Server+"/mcp", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.Token)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(raw))
	}
	return string(raw), nil
}

func printUsage() {
	fmt.Println(`DevHub CLI（终端辅助工具 · 零 AI 依赖可用）

用法:
  devhub-cli login --server <URL> --token <dh_pat_...>
  devhub-cli sync [--dry-run | --expect-rev N] <REQ_ID> @<Markdown文件>
  devhub-cli status --req <REQ_ID>
  devhub-cli probe --req <REQ_ID>
  devhub-cli ack --entry <ENTRY_ID> --resolution <RES_ID> [--note <说明>]
  devhub-cli link-commit --item <WORK_ITEM_ID> --repo <REPO_ID> --sha <COMMIT> [--ac ac.1,ac.2] [--verified]
  devhub-cli mcp --print-config [--server <URL>] [--token <PAT>] [--format claude|codex|cursor|antigravity]
  devhub-cli help`)
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		return
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "help", "-h", "--help":
		printUsage()

	case "login":
		fs := flag.NewFlagSet("login", flag.ExitOnError)
		server := fs.String("server", "", "DevHub 服务地址，如 http://127.0.0.1:8080")
		token := fs.String("token", "", "个人访问令牌 (dh_pat_...)")
		_ = fs.Parse(args)
		if *server == "" || *token == "" {
			fmt.Fprintln(os.Stderr, "错误: --server 与 --token 均为必填")
			os.Exit(1)
		}
		if err := saveConfig(cliConfig{Server: strings.TrimRight(*server, "/"), Token: *token}); err != nil {
			fmt.Fprintf(os.Stderr, "保存配置失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("配置已保存到 %s\n", configPath())

	case "sync":
		if err := syncFile(loadConfig(), args, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

	case "status":
		fs := flag.NewFlagSet("status", flag.ExitOnError)
		reqID := fs.String("req", "", "需求 ID")
		_ = fs.Parse(args)
		if *reqID == "" {
			fmt.Fprintln(os.Stderr, "错误: 请通过 --req 指定需求 ID")
			os.Exit(1)
		}
		out, err := callMCPTool(loadConfig(), "req_inspect", map[string]any{
			"req_id": *reqID,
			"views":  []string{"overview", "entries", "drift", "ac_coverage"},
		})
		mustPrint(out, err)

	case "probe":
		fs := flag.NewFlagSet("probe", flag.ExitOnError)
		reqID := fs.String("req", "", "需求 ID")
		_ = fs.Parse(args)
		if *reqID == "" {
			fmt.Fprintln(os.Stderr, "错误: 请通过 --req 指定需求 ID")
			os.Exit(1)
		}
		out, err := callMCPTool(loadConfig(), "drift_check", map[string]any{
			"req_id": *reqID,
			"action": "check",
		})
		mustPrint(out, err)

	case "ack":
		fs := flag.NewFlagSet("ack", flag.ExitOnError)
		entryID := fs.String("entry", "", "条目 ID")
		resID := fs.String("resolution", "", "最新澄清 ID")
		note := fs.String("note", "CLI 标记已合入基线", "备注")
		_ = fs.Parse(args)
		if *entryID == "" || *resID == "" {
			fmt.Fprintln(os.Stderr, "错误: --entry 与 --resolution 均为必填")
			os.Exit(1)
		}
		out, err := callMCPTool(loadConfig(), "resolve_add", map[string]any{
			"entry_id":      *entryID,
			"action":        "applied",
			"resolution_id": *resID,
			"note":          *note,
		})
		mustPrint(out, err)

	case "link-commit":
		fs := flag.NewFlagSet("link-commit", flag.ExitOnError)
		itemID := fs.String("item", "", "工位 ID")
		repoID := fs.String("repo", "", "仓库 ID")
		sha := fs.String("sha", "", "Git Commit SHA")
		acRaw := fs.String("ac", "", "覆盖的 AC（逗号分隔）")
		verified := fs.Bool("verified", true, "验证命令是否通过")
		note := fs.String("note", "", "提交说明")
		_ = fs.Parse(args)
		if *itemID == "" || *repoID == "" || *sha == "" {
			fmt.Fprintln(os.Stderr, "错误: --item、--repo、--sha 均为必填")
			os.Exit(1)
		}
		var acs []string
		for _, p := range strings.Split(*acRaw, ",") {
			if t := strings.TrimSpace(p); t != "" {
				acs = append(acs, t)
			}
		}
		out, err := callMCPTool(loadConfig(), "work_item_action", map[string]any{
			"action":        "link_commit",
			"work_item_id":  *itemID,
			"repo_id":       *repoID,
			"commit_sha":    *sha,
			"ac_refs":       acs,
			"verify_passed": *verified,
			"note":          *note,
		})
		mustPrint(out, err)

	case "mcp":
		fs := flag.NewFlagSet("mcp", flag.ExitOnError)
		printCfg := fs.Bool("print-config", true, "输出客户端 MCP JSON 配置")
		server := fs.String("server", "", "服务地址")
		token := fs.String("token", "", "PAT 令牌")
		_ = fs.String("format", "claude", "客户端格式: claude|codex|cursor|antigravity")
		_ = fs.Parse(args)
		if *printCfg {
			cfg := loadConfig()
			url := strings.TrimRight(*server, "/")
			if url == "" {
				url = cfg.Server
			}
			if url == "" {
				url = "http://127.0.0.1:8080"
			}
			tok := *token
			if tok == "" {
				tok = "${DEVHUB_PAT}"
			}
			snippet := map[string]any{
				"mcpServers": map[string]any{
					"devhub": map[string]any{
						"type": "http",
						"url":  url + "/mcp",
						"headers": map[string]any{
							"Authorization": "Bearer " + tok,
						},
					},
				},
			}
			b, _ := json.MarshalIndent(snippet, "", "  ")
			fmt.Println(string(b))
		}

	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func mustPrint(out string, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "执行失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(out)
}
