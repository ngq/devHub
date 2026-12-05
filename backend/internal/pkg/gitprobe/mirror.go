package gitprobe

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// GitRef 描述仓库中的一个分支或标签引用。
type GitRef struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"` // branch|tag
	Commit string `json:"commit"`
}

// MirrorRoot 返回服务端托管只读裸仓库的根目录（优先读取 DEVHUB_MIRROR_DIR）。
func MirrorRoot() string {
	if v := strings.TrimSpace(os.Getenv("DEVHUB_MIRROR_DIR")); v != "" {
		return v
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".devhub", "repos")
	}
	return filepath.Join(os.TempDir(), "devhub-repos")
}

// SyncBareMirror 拉取或增量更新一个只读裸仓库（不落盘明文 Token 到 .git/config）。
func SyncBareMirror(ctx context.Context, remoteURL, authToken, targetDir string) (headCommit string, err error) {
	remoteURL = strings.TrimSpace(remoteURL)
	if remoteURL == "" {
		return "", fmt.Errorf("remote_url 不能为空")
	}
	if !strings.HasPrefix(remoteURL, "https://") && !strings.HasPrefix(remoteURL, "http://") && !strings.HasPrefix(remoteURL, "file://") {
		return "", fmt.Errorf("仅支持 http(s):// 或 file:// 协议的只读拉取")
	}
	if err := os.MkdirAll(filepath.Dir(targetDir), 0o755); err != nil {
		return "", fmt.Errorf("创建镜像目录失败: %w", err)
	}

	syncCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()

	authArgs := buildAuthArgs(remoteURL, authToken)

	if _, statErr := os.Stat(filepath.Join(targetDir, "HEAD")); os.IsNotExist(statErr) {
		args := append(authArgs, "clone", "--bare", remoteURL, targetDir)
		if out, runErr := runGitSync(syncCtx, "", args...); runErr != nil {
			return "", fmt.Errorf("git clone --bare 失败: %s", sanitizeGitErr(out, authToken))
		}
	} else {
		args := append([]string{"-C", targetDir}, authArgs...)
		args = append(args, "fetch", "--prune", remoteURL, "+refs/heads/*:refs/heads/*", "+refs/tags/*:refs/tags/*")
		if out, runErr := runGitSync(syncCtx, "", args...); runErr != nil {
			return "", fmt.Errorf("git fetch 失败: %s", sanitizeGitErr(out, authToken))
		}
	}

	headCommit, _ = NewProber(targetDir).Head(ctx)
	return headCommit, nil
}

func buildAuthArgs(remoteURL, token string) []string {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	u, err := url.Parse(remoteURL)
	if err != nil {
		return nil
	}
	// GitHub / GitLab / Gitee 均兼容 Basic oauth2:<token> 或 git:<token>
	basic := base64.StdEncoding.EncodeToString([]byte("oauth2:" + token))
	return []string{"-c", fmt.Sprintf("http.%s://%s/.extraheader=Authorization: Basic %s", u.Scheme, u.Host, basic)}
}

func runGitSync(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return strings.TrimSpace(buf.String()), err
}

func sanitizeGitErr(msg, token string) string {
	if token != "" {
		msg = strings.ReplaceAll(msg, token, "***")
	}
	if len(msg) > 400 {
		msg = msg[:400] + "..."
	}
	return msg
}

// ListRefs 枚举仓库全部分支与标签（兼容裸仓库与普通工作树仓库）。
func ListRefs(ctx context.Context, repoPath string) ([]GitRef, error) {
	if strings.TrimSpace(repoPath) == "" {
		return nil, fmt.Errorf("repoPath 不能为空")
	}
	runCtx, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()
	cmd := exec.CommandContext(
		runCtx,
		"git", "-C", repoPath,
		"for-each-ref",
		"--sort=-committerdate",
		"--format=%(refname:short)|%(objectname:short)|%(refname)",
		"refs/heads", "refs/remotes/origin", "refs/tags",
	)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("读取分支列表失败: %w", err)
	}

	seen := map[string]bool{}
	var refs []GitRef
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 3)
		if len(parts) < 3 {
			continue
		}
		name, sha, full := parts[0], parts[1], parts[2]
		if name == "origin/HEAD" || name == "HEAD" {
			continue
		}
		kind := "branch"
		if strings.HasPrefix(full, "refs/tags/") {
			kind = "tag"
		} else if strings.HasPrefix(name, "origin/") {
			name = strings.TrimPrefix(name, "origin/")
		}
		key := kind + ":" + name
		if seen[key] {
			continue
		}
		seen[key] = true
		refs = append(refs, GitRef{Name: name, Kind: kind, Commit: sha})
	}
	return refs, nil
}

// ListTreeFiles 按指定分支/引用列出仓库文件相对路径（零 checkout，天然支持裸仓库）。
func ListTreeFiles(ctx context.Context, repoPath, ref, prefix string, limit int) ([]string, error) {
	if ref == "" {
		ref = "HEAD"
	}
	if err := validateRef(ref); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	p := NewProber(repoPath)
	args := []string{"ls-tree", "-r", "--name-only", ref}
	if strings.TrimSpace(prefix) != "" {
		cleanPrefix, err := p.assertInsideRepo(prefix)
		if err != nil {
			return nil, err
		}
		args = append(args, "--", cleanPrefix)
	}
	out, err := p.run(ctx, p.effectiveTimeout(false), args...)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		files = append(files, line)
		if len(files) >= limit {
			break
		}
	}
	return files, nil
}
