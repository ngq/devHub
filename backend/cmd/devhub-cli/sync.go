package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type syncReply struct {
	ReqID         string `json:"req_id"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	Rev           int    `json:"rev"`
	State         string `json:"state"`
	PreviousBytes int    `json:"previous_bytes"`
}

func syncCall(cfg cliConfig, id, text string, rev *int, images map[string][]byte) (syncReply, error) {
	var reply syncReply
	args := map[string]any{"req_id": id, "prd_md": text}
	if rev != nil {
		args["expect_rev"] = *rev
		if len(images) > 0 {
			args["images"] = images
		}
	}
	raw, err := callMCPTool(cfg, "req_sync", args)
	if err != nil {
		return reply, err
	}
	var rpc struct {
		Error  *struct{ Message string } `json:"error"`
		Result struct {
			IsError bool                    `json:"isError"`
			Content []struct{ Text string } `json:"content"`
		} `json:"result"`
	}
	if err = json.Unmarshal([]byte(raw), &rpc); err != nil {
		return reply, err
	}
	if rpc.Error != nil {
		return reply, fmt.Errorf("MCP: %s", rpc.Error.Message)
	}
	if len(rpc.Result.Content) != 1 {
		return reply, fmt.Errorf("缺少同步回执")
	}
	payload := rpc.Result.Content[0].Text
	if rpc.Result.IsError {
		return reply, fmt.Errorf("同步失败: %s", payload)
	}
	if err = json.Unmarshal([]byte(payload), &reply); err != nil {
		return reply, err
	}
	if reply.ReqID == "" || reply.Key == "" || reply.Rev < 0 {
		return reply, fmt.Errorf("无效同步回执")
	}
	return reply, nil
}

func syncFile(cfg cliConfig, args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	preview := fs.Bool("dry-run", false, "只核对，不写入")
	expected := fs.Int("expect-rev", -1, "已核对的线上版本号")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 || *expected < -1 {
		return fmt.Errorf("用法：devhub-cli sync [--dry-run | --expect-rev N] REQ-004 @docs/需求.md")
	}
	path := strings.TrimPrefix(fs.Arg(1), "@")
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
	default:
		return fmt.Errorf("请指定 .md 或 .markdown 文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	const maxSize = 8 << 20
	body, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return err
	}
	if len(body) > maxSize || !utf8.Valid(body) {
		return fmt.Errorf("文件需为不超过 8 MiB 的 UTF-8 Markdown")
	}
	text, images, err := collectImages(filepath.Dir(path), bytes.TrimPrefix(body, []byte("\uFEFF")))
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" || strings.ContainsRune(text, 0) {
		return fmt.Errorf("文件为空或不是文本，未同步")
	}
	result, err := syncCall(cfg, fs.Arg(0), text, nil, nil)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s %q (%s) · rev %d · 线上 %d 字节 → 本地 %d 字节\n", result.Key, result.Title, result.ReqID, result.Rev, result.PreviousBytes, len(text))
	fmt.Fprintf(stdout, "本地图片：%d 张（按内容去重）\n", len(images))
	if result.State == "unchanged" {
		fmt.Fprintln(stdout, "内容相同，无需同步")
		return nil
	}
	if result.State != "preview" {
		return fmt.Errorf("无效的预检结果")
	}
	if *preview {
		fmt.Fprintln(stdout, "正文不同，未写入")
		return nil
	}
	if *expected >= 0 {
		if *expected != result.Rev {
			return fmt.Errorf("期望 rev %d，线上 rev %d，请先核对", *expected, result.Rev)
		}
	} else if result.Rev > 0 {
		fmt.Fprint(stdout, "将同步本地图片并替换线上需求原文，输入 yes 确认：")
		scanner := bufio.NewScanner(stdin)
		if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != "yes" {
			return fmt.Errorf("已取消，未写入")
		}
	}
	receipt, err := syncCall(cfg, result.ReqID, text, &result.Rev, images)
	if err != nil {
		return err
	}
	if receipt.ReqID != result.ReqID || (receipt.State != "synced" && receipt.State != "unchanged") {
		return fmt.Errorf("写入回执异常，请检查线上版本")
	}
	check, err := syncCall(cfg, result.ReqID, text, nil, nil)
	if err != nil {
		return fmt.Errorf("已提交但回读失败：%w", err)
	}
	if check.ReqID != receipt.ReqID || check.State != "unchanged" || check.Rev != receipt.Rev {
		return fmt.Errorf("回读版本或内容已变化，请检查线上正文")
	}
	fmt.Fprintf(stdout, "已同步并回读核对：%s rev %d · %s/reqs/%s/prd\n", check.Key, check.Rev, cfg.Server, check.ReqID)
	return nil
}
