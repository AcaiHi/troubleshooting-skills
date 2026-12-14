# Changelog

本檔案記錄 `troubleshooting-skills` 與 `skill-ts` CLI 的版本演進與關鍵設計紀錄。

---

## [1.0.0] - 2026-12-14

首度發佈 `AcaiHi/troubleshooting-skills`：建立白天前線 Skill 排錯手冊與零依賴 Go 發射器 `skill-ts`（#1）。

### Added
- **零依賴 Go CLI（`src/`、`skill-ts`）**：
  - `repos`：依據設定優先序（`--root` -> `SKILL_TS_WORKSPACE` -> `SKILL_TS_CONFIG`／`UserConfigDir` -> 工作目錄／Git 根上層）自動掃描公開自研倉庫，支援 SSH／HTTPS GitHub 遠端解析、`gh repo view` 排除私有倉庫與 `--offline` 模式。
  - `worktree open` / `close`：於系統暫存目錄建立與清理隔離 `git worktree`（`skill-ts-<skill>-*`），完全不碰工作區 `main` 與正式 `bin/`。
  - `issue` / `pr`：強制透過 `--body-file` 讀取並剝除 UTF-8 BOM、驗證合法 UTF-8 與正規化 LF，分離掃描檔（`title + body`）與遞交檔（`body`），於任何推送或 `gh` 呼叫前強制通過 `skill-lint check --file ... --pii` 硬閘門；`pr` 並檢查 `--worktree` 規範與 `rev-list --count <base>..<head> > 0`。
- **完整 `-race` 測試與微基準測試**：覆蓋工作樹隔離、PII 硬閘門擋單（Email、電話、`banned_terms`）、非法 UTF-8 拒絕、零超前提交攔截與效能基準測試（`ParseGitHubRemote` ~30.3 ns/op、`ValidateAndNormalizeBody` ~209 MB/s）。
- **雙路徑手冊與開源門面**：新增 `SKILL.md`、`AGENTS.md`（17 行）、雙語 `README.md`／`README.en.md`、`MIT LICENSE`、`actflow --theme clean --strict-uml`（0E/0W）中英文純向量流程圖、CI/CD 工作流程與多模型 Fresh Eval 實測紀錄（`evals/eval-record.json`）。
