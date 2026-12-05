package gitprobe

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrCommandNotAllowed = errors.New("gitprobe: subcommand is not allowed")
	ErrPathOutsideRepo   = errors.New("gitprobe: path escapes repository root")
	ErrOutputTooLarge    = errors.New("gitprobe: command output exceeds max bytes limit")
	ErrBinaryFile        = errors.New("gitprobe: binary file content is not supported")
)

// 白名单：仅允许只读子命令。
var allowedCommands = map[string]bool{
	"rev-parse": true,
	"show":      true,
	"diff":      true,
	"cat-file":  true,
	"grep":      true,
	"ls-tree":   true,
	"log":       true,
}

// 显式黑名单：便于审计，防止未来新增白名单时误放行写或远端操作。
var forbiddenCommands = map[string]bool{
	"push":     true,
	"commit":   true,
	"checkout": true,
	"reset":    true,
	"clean":    true,
	"config":   true,
	"fetch":    true,
	"pull":     true,
	"clone":    true,
	"merge":    true,
	"rebase":   true,
	"stash":    true,
}

const (
	DefaultTimeout     = 10 * time.Second
	DefaultDiffTimeout = 30 * time.Second
	DefaultMaxBytes    = 1 << 20 // 1 MiB
)

// Prober 封装针对单个本地只读仓库的 Git 安全探测入口。
type Prober struct {
	RepoPath    string
	Timeout     time.Duration
	DiffTimeout time.Duration
	MaxBytes    int
}

// NewProber 创建带默认安全边界的只读探测器。
func NewProber(repoPath string) *Prober {
	return &Prober{
		RepoPath:    repoPath,
		Timeout:     DefaultTimeout,
		DiffTimeout: DefaultDiffTimeout,
		MaxBytes:    DefaultMaxBytes,
	}
}

// Head 返回仓库当前 HEAD commit sha。
func (p *Prober) Head(ctx context.Context) (string, error) {
	out, err := p.run(ctx, p.effectiveTimeout(false), "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// ObjectType 校验指定 commit/对象真实存在并返回其类型（如 commit/blob/tree）。
func (p *Prober) ObjectType(ctx context.Context, rev string) (string, error) {
	if err := validateRef(rev); err != nil {
		return "", err
	}
	out, err := p.run(ctx, p.effectiveTimeout(false), "cat-file", "-t", rev)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// ReadFile 读取指定 commit 下相对路径文件内容（拒绝越界路径、超大文件与二进制文件）。
func (p *Prober) ReadFile(ctx context.Context, commit, relPath string) ([]byte, error) {
	if err := validateRef(commit); err != nil {
		return nil, err
	}
	cleanRel, err := p.assertInsideRepo(relPath)
	if err != nil {
		return nil, err
	}
	out, err := p.run(ctx, p.effectiveTimeout(false), "show", fmt.Sprintf("%s:%s", commit, cleanRel))
	if err != nil {
		return nil, err
	}
	if isBinary(out) {
		return nil, ErrBinaryFile
	}
	return out, nil
}

// DiffFiles 返回 base..head 之间变更的文件相对路径列表。
func (p *Prober) DiffFiles(ctx context.Context, base, head string) ([]string, error) {
	if err := validateRef(base); err != nil {
		return nil, err
	}
	if err := validateRef(head); err != nil {
		return nil, err
	}
	out, err := p.run(ctx, p.effectiveTimeout(true), "diff", "--name-only", base+".."+head)
	if err != nil {
		return nil, err
	}
	return splitNonEmptyLines(string(out)), nil
}

// CommitFiles 返回单个 commit 修改的文件列表。
func (p *Prober) CommitFiles(ctx context.Context, commit string) ([]string, error) {
	if err := validateRef(commit); err != nil {
		return nil, err
	}
	out, err := p.run(ctx, p.effectiveTimeout(false), "diff", "--name-only", commit+"~1.."+commit)
	if err != nil {
		// 兼容 root commit
		out, err = p.run(ctx, p.effectiveTimeout(false), "show", "--pretty=format:", "--name-only", commit)
		if err != nil {
			return nil, err
		}
	}
	return splitNonEmptyLines(string(out)), nil
}

// Grep 在指定 commit 的指定文件（可选）中按固定字符串查找匹配行。
func (p *Prober) Grep(ctx context.Context, commit, pattern, relPath string) ([]string, error) {
	if err := validateRef(commit); err != nil {
		return nil, err
	}
	args := []string{"grep", "-n", "-F", "-e", pattern, commit}
	if strings.TrimSpace(relPath) != "" {
		cleanRel, err := p.assertInsideRepo(relPath)
		if err != nil {
			return nil, err
		}
		args = append(args, "--", cleanRel)
	}
	out, err := p.run(ctx, p.effectiveTimeout(false), args...)
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return nil, nil // git grep 无匹配返回退出码 1
		}
		return nil, err
	}
	return splitNonEmptyLines(string(out)), nil
}

func (p *Prober) effectiveTimeout(isDiff bool) time.Duration {
	if isDiff {
		if p.DiffTimeout > 0 {
			return p.DiffTimeout
		}
		return DefaultDiffTimeout
	}
	if p.Timeout > 0 {
		return p.Timeout
	}
	return DefaultTimeout
}

func (p *Prober) maxBytes() int {
	if p.MaxBytes > 0 {
		return p.MaxBytes
	}
	return DefaultMaxBytes
}

func (p *Prober) assertInsideRepo(relPath string) (string, error) {
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" || filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) {
		return "", ErrPathOutsideRepo
	}
	cleanRel := filepath.ToSlash(filepath.Clean(trimmed))
	if cleanRel == "." || cleanRel == ".." || strings.HasPrefix(cleanRel, "../") {
		return "", ErrPathOutsideRepo
	}
	absRoot, err := filepath.Abs(p.RepoPath)
	if err != nil {
		return "", err
	}
	absTarget, err := filepath.Abs(filepath.Join(absRoot, filepath.FromSlash(cleanRel)))
	if err != nil {
		return "", err
	}
	if absTarget != absRoot && !strings.HasPrefix(absTarget, absRoot+string(filepath.Separator)) {
		return "", ErrPathOutsideRepo
	}
	return cleanRel, nil
}

func validateRef(ref string) error {
	trimmed := strings.TrimSpace(ref)
	if trimmed == "" || strings.HasPrefix(trimmed, "-") || strings.ContainsAny(trimmed, " \t\r\n") {
		return fmt.Errorf("gitprobe: invalid git ref %q", ref)
	}
	return nil
}

// run 是全系统唯一的 git 进程执行收口点。
func (p *Prober) run(ctx context.Context, timeout time.Duration, args ...string) ([]byte, error) {
	if len(args) == 0 || !allowedCommands[args[0]] || forbiddenCommands[args[0]] {
		return nil, ErrCommandNotAllowed
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, "git", args...)
	cmd.Dir = p.RepoPath
	cmd.Env = safeGitEnv()

	buf := &limitedBuffer{limit: p.maxBytes()}
	cmd.Stdout = buf
	cmd.Stderr = io.Discard

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	if buf.truncated {
		return nil, ErrOutputTooLarge
	}
	return buf.buf.Bytes(), nil
}

// safeGitEnv 清空所有 GIT_* 注入面，仅保留 PATH/HOME/LANG 并强制非交互无锁参数。
func safeGitEnv() []string {
	env := make([]string, 0, 8)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GIT_") {
			continue
		}
		if strings.HasPrefix(kv, "PATH=") ||
			strings.HasPrefix(kv, "HOME=") ||
			strings.HasPrefix(kv, "LANG=") ||
			strings.HasPrefix(kv, "LC_") {
			env = append(env, kv)
		}
	}
	env = append(env,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_PAGER=cat",
	)
	return env
}

type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if l.truncated {
		return len(p), nil
	}
	remain := l.limit - l.buf.Len()
	if remain <= 0 {
		l.truncated = true
		return len(p), nil
	}
	if len(p) > remain {
		l.buf.Write(p[:remain])
		l.truncated = true
		return len(p), nil
	}
	l.buf.Write(p)
	return len(p), nil
}

func isBinary(data []byte) bool {
	checkLen := min(len(data), 8192)
	return bytes.IndexByte(data[:checkLen], 0) >= 0
}

func splitNonEmptyLines(s string) []string {
	raw := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return out
}
