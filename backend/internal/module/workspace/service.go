package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/gitprobe"
)

// Service 封装工作区管理、Git 只读探测、符号提取缓存与两级漂移判定业务逻辑。
type Service struct {
	store *Store
}

func NewService(store *Store) *Service {
	return &Service{store: store}
}

func (s *Service) CreateWorkspace(ctx context.Context, name string) (*model.Workspace, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.BadRequest("工作区名称不能为空")
	}
	return s.store.CreateWorkspace(ctx, name)
}

func (s *Service) ListWorkspaces(ctx context.Context) ([]model.Workspace, error) {
	return s.store.ListWorkspaces(ctx)
}

func (s *Service) CreateRepo(ctx context.Context, r *model.Repo) (*model.Repo, error) {
	if strings.TrimSpace(r.WorkspaceID) == "" || strings.TrimSpace(r.Name) == "" || strings.TrimSpace(r.LocalPath) == "" {
		return nil, errors.BadRequest("workspace_id、name、local_path 均不能为空")
	}
	return s.store.CreateRepo(ctx, r)
}

func (s *Service) ListRepos(ctx context.Context, workspaceID string) ([]model.Repo, error) {
	return s.store.ListRepos(ctx, workspaceID)
}

// CodeReadResult 返回截断保护后的只读源码内容。
type CodeReadResult struct {
	RepoID    string `json:"repo_id"`
	Commit    string `json:"commit"`
	Path      string `json:"path"`
	Content   string `json:"content"`
	Truncated bool   `json:"truncated"`
}

func (s *Service) CodeRead(ctx context.Context, repoID, commit, relPath string, maxBytes int) (*CodeReadResult, error) {
	repo, err := s.store.GetRepo(ctx, repoID)
	if err != nil {
		return nil, err
	}
	prober := gitprobe.NewProber(repo.LocalPath)
	if strings.TrimSpace(commit) == "" || strings.EqualFold(commit, "HEAD") {
		head, err := prober.Head(ctx)
		if err != nil {
			return nil, errors.BadRequest(fmt.Sprintf("获取 HEAD 失败: %v", err))
		}
		commit = head
		_ = s.store.UpdateRepoHead(ctx, repo.ID, head)
	}
	data, err := prober.ReadFile(ctx, commit, relPath)
	if err != nil {
		return nil, errors.BadRequest(fmt.Sprintf("读取文件失败: %v", err))
	}
	truncated := false
	if maxBytes > 0 && len(data) > maxBytes {
		data = data[:maxBytes]
		truncated = true
	}
	return &CodeReadResult{
		RepoID:    repo.ID,
		Commit:    commit,
		Path:      relPath,
		Content:   string(data),
		Truncated: truncated,
	}, nil
}

// CodeSymbol 定位指定 commit 下的代码符号、计算 evidence_hash 并写入 dh_code_fact 缓存。
func (s *Service) CodeSymbol(ctx context.Context, repoID, commit, filePath, symbol, summary, constraint string) (*CodeFact, error) {
	repo, err := s.store.GetRepo(ctx, repoID)
	if err != nil {
		return nil, err
	}
	prober := gitprobe.NewProber(repo.LocalPath)
	if strings.TrimSpace(commit) == "" || strings.EqualFold(commit, "HEAD") {
		head, err := prober.Head(ctx)
		if err != nil {
			return nil, errors.BadRequest(fmt.Sprintf("获取 HEAD 失败: %v", err))
		}
		commit = head
		_ = s.store.UpdateRepoHead(ctx, repo.ID, head)
	}
	src, err := prober.ReadFile(ctx, commit, filePath)
	if err != nil {
		return nil, errors.BadRequest(fmt.Sprintf("读取源码失败: %v", err))
	}
	extracted, ok := gitprobe.ExtractSymbol(filePath, src, symbol)
	if !ok {
		return nil, errors.NotFound(fmt.Sprintf("在 %s@%s 中未找到符号 %s", filePath, commit, symbol))
	}
	if strings.TrimSpace(summary) == "" {
		summary = fmt.Sprintf("%s %s (%s:%d-%d)", extracted.Kind, extracted.Symbol, extracted.FilePath, extracted.LineStart, extracted.LineEnd)
	}
	return s.store.UpsertCodeFact(ctx, &CodeFact{
		RepoID:       repo.ID,
		CommitSHA:    commit,
		Symbol:       extracted.Symbol,
		FilePath:     extracted.FilePath,
		LineStart:    extracted.LineStart,
		LineEnd:      extracted.LineEnd,
		Kind:         extracted.Kind,
		Summary:      summary,
		Constraint:   constraint,
		EvidenceHash: extracted.EvidenceHash,
	})
}

// ClientCodeSymbolInput 支持本地 IDE（方式 3）直报源码符号与片段哈希，无需服务端挂载 Git 源码。
type ClientCodeSymbolInput struct {
	WorkspaceID  string
	RepoID       string
	RepoName     string
	Commit       string
	FilePath     string
	LineStart    int
	LineEnd      int
	Kind         string
	Symbol       string
	SnippetHash  string
	EvidenceHash string
	Summary      string
	Constraint   string
}

// ReportClientCodeSymbol 将客户端本地读码提取的符号证据写入 dh_code_fact；必要时自动注册/复用 client 模式仓库记录。
func (s *Service) ReportClientCodeSymbol(ctx context.Context, in ClientCodeSymbolInput) (*CodeFact, error) {
	in.Commit = strings.TrimSpace(in.Commit)
	in.FilePath = strings.TrimSpace(in.FilePath)
	in.Symbol = strings.TrimSpace(in.Symbol)
	if in.Commit == "" {
		return nil, errors.BadRequest("客户端直报代码证据时 commit 不能为空")
	}
	if in.FilePath == "" || in.Symbol == "" {
		return nil, errors.BadRequest("file_path 与 symbol 不能为空")
	}

	repoID := strings.TrimSpace(in.RepoID)
	if repoID != "" && !strings.EqualFold(repoID, "local") {
		if _, err := s.store.GetRepo(ctx, repoID); err != nil {
			repoID = ""
		}
	} else {
		repoID = ""
	}

	if repoID == "" {
		wsID := strings.TrimSpace(in.WorkspaceID)
		if wsID == "" {
			wsList, err := s.store.ListWorkspaces(ctx)
			if err != nil || len(wsList) == 0 {
				return nil, errors.BadRequest("未找到可用工作区，请先创建工作区或提供有效的 repo_id")
			}
			wsID = wsList[0].ID
		}
		repoName := strings.TrimSpace(in.RepoName)
		if repoName == "" {
			repoName = "local-ide"
		}
		repos, _ := s.store.ListRepos(ctx, wsID)
		for _, r := range repos {
			if strings.EqualFold(r.Name, repoName) {
				repoID = r.ID
				break
			}
		}
		if repoID == "" {
			created, err := s.store.CreateRepo(ctx, &model.Repo{
				WorkspaceID:   wsID,
				Name:          repoName,
				LocalPath:     "client://" + repoName,
				DefaultBranch: "main",
				ProbeMode:     "client",
				SyncStatus:    "synced",
				HeadCommit:    in.Commit,
			})
			if err != nil {
				return nil, err
			}
			repoID = created.ID
		}
	}

	evidenceHash := strings.TrimSpace(in.EvidenceHash)
	if evidenceHash == "" {
		evidenceHash = strings.TrimSpace(in.SnippetHash)
	}
	if evidenceHash == "" {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d-%d:%s:%s", in.FilePath, in.LineStart, in.LineEnd, in.Symbol, in.Summary)))
		evidenceHash = hex.EncodeToString(sum[:])
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = "client_evidence"
	}
	lineEnd := in.LineEnd
	if lineEnd < in.LineStart {
		lineEnd = in.LineStart
	}
	summary := strings.TrimSpace(in.Summary)
	if summary == "" {
		summary = fmt.Sprintf("%s %s (%s:%d-%d)", kind, in.Symbol, in.FilePath, in.LineStart, lineEnd)
	}
	_ = s.store.UpdateRepoHead(ctx, repoID, in.Commit)

	return s.store.UpsertCodeFact(ctx, &CodeFact{
		RepoID:       repoID,
		CommitSHA:    in.Commit,
		Symbol:       in.Symbol,
		FilePath:     in.FilePath,
		LineStart:    in.LineStart,
		LineEnd:      lineEnd,
		Kind:         kind,
		Summary:      summary,
		Constraint:   strings.TrimSpace(in.Constraint),
		EvidenceHash: evidenceHash,
	})
}

// DriftCheck 执行两级漂移判定（file 级保底 + symbol 级消噪）并将结果物化写入 dh_code_drift。
func (s *Service) DriftCheck(ctx context.Context, reqID string) ([]*CodeDrift, error) {
	groundings, err := s.store.ListGroundingsByReq(ctx, reqID)
	if err != nil {
		return nil, err
	}
	if len(groundings) == 0 {
		return nil, errors.BadRequest("该需求尚未建立接地清单（grounding），无法探测漂移")
	}

	results := make([]*CodeDrift, 0, len(groundings))
	for _, g := range groundings {
		repo, err := s.store.GetRepo(ctx, g.RepoID)
		if err != nil {
			return nil, err
		}
		prober := gitprobe.NewProber(repo.LocalPath)
		head, err := prober.Head(ctx)
		if err != nil {
			return nil, errors.BadRequest(fmt.Sprintf("探测仓库 %s HEAD 失败: %v", repo.Name, err))
		}
		_ = s.store.UpdateRepoHead(ctx, repo.ID, head)

		var readFiles, symbols []string
		_ = json.Unmarshal(g.ReadFiles, &readFiles)
		_ = json.Unmarshal(g.Symbols, &symbols)

		var changedFiles []string
		if g.CommitSHA != head {
			changedFiles, err = prober.DiffFiles(ctx, g.CommitSHA, head)
			if err != nil {
				return nil, errors.BadRequest(fmt.Sprintf("计算 diff %s..%s 失败: %v", g.CommitSHA, head, err))
			}
		}

		// step 1: file 级粗粒度命中
		hitFiles := make([]string, 0)
		for _, cf := range changedFiles {
			if slices.Contains(readFiles, cf) {
				hitFiles = append(hitFiles, cf)
			}
		}

		// step 2: symbol 级细粒度哈希比对
		hitSymbols := make([]string, 0)
		for _, sym := range symbols {
			baseFact, err := s.store.GetCodeFact(ctx, repo.ID, g.CommitSHA, sym)
			if err != nil || baseFact == nil {
				continue
			}
			headSrc, readErr := prober.ReadFile(ctx, head, baseFact.FilePath)
			if readErr != nil {
				hitSymbols = append(hitSymbols, sym)
				continue
			}
			headExtracted, ok := gitprobe.ExtractSymbol(baseFact.FilePath, headSrc, sym)
			if !ok {
				hitSymbols = append(hitSymbols, sym)
				continue
			}
			// 缓存 HEAD 符号事实供 v_symbol_drift_detail 使用
			_, _ = s.store.UpsertCodeFact(ctx, &CodeFact{
				RepoID:       repo.ID,
				CommitSHA:    head,
				Symbol:       headExtracted.Symbol,
				FilePath:     headExtracted.FilePath,
				LineStart:    headExtracted.LineStart,
				LineEnd:      headExtracted.LineEnd,
				Kind:         headExtracted.Kind,
				Summary:      baseFact.Summary,
				Constraint:   baseFact.Constraint,
				EvidenceHash: headExtracted.EvidenceHash,
			})
			if headExtracted.EvidenceHash != baseFact.EvidenceHash {
				hitSymbols = append(hitSymbols, sym)
			}
		}

		// step 3: 优先级判定（symbol > file > none）
		driftLevel := "none"
		if len(hitSymbols) > 0 {
			driftLevel = "symbol"
		} else if len(hitFiles) > 0 {
			driftLevel = "file"
		}

		changedJSON, _ := json.Marshal(changedFiles)
		hitFilesJSON, _ := json.Marshal(hitFiles)
		hitSymbolsJSON, _ := json.Marshal(hitSymbols)

		saved, err := s.store.UpsertCodeDrift(ctx, &CodeDrift{
			GroundingID:  g.ID,
			ReqID:        g.ReqID,
			RepoID:       g.RepoID,
			BaseCommit:   g.CommitSHA,
			HeadCommit:   head,
			DriftLevel:   driftLevel,
			ChangedFiles: changedJSON,
			HitFiles:     hitFilesJSON,
			HitSymbols:   hitSymbolsJSON,
		})
		if err != nil {
			return nil, err
		}
		results = append(results, saved)
	}
	return results, nil
}

// DriftStatus 仅读物化视图，不触发外部 git 命令。
func (s *Service) DriftStatus(ctx context.Context, reqID string) ([]DriftStatusView, error) {
	return s.store.GetDriftStatus(ctx, reqID)
}

// WaiveFileDrift 对 file 级漂移做人工显式豁免（严禁豁免 symbol 级漂移）。
func (s *Service) WaiveFileDrift(ctx context.Context, codeDriftID, actorID, reason string) (*DriftWaiver, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, errors.BadRequest("豁免理由不能为空")
	}
	cd, err := s.store.GetCodeDrift(ctx, codeDriftID)
	if err != nil {
		return nil, err
	}
	if cd.DriftLevel != "file" {
		return nil, errors.BadRequest("仅允许对 file 级漂移执行豁免；symbol 级漂移必须重新澄清复核")
	}
	return s.store.CreateDriftWaiver(ctx, &DriftWaiver{
		CodeDriftID: cd.ID,
		ReqID:       cd.ReqID,
		ActorID:     actorID,
		Reason:      strings.TrimSpace(reason),
	})
}
