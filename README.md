# troubleshooting-skills：白天現場修好 Skill、安全回流不漏隱私

[![CI](https://github.com/AcaiHi/troubleshooting-skills/actions/workflows/ci.yml/badge.svg)](https://github.com/AcaiHi/troubleshooting-skills/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AcaiHi/troubleshooting-skills)](https://github.com/AcaiHi/troubleshooting-skills/releases)
[![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)](src/go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

**繁體中文** | [English](README.en.md)

工作到一半，手上的自研 Skill 突然踩到 Bug、旗標過期或文件漏寫，這時候最容易發生兩種悲劇：一是花半小時現場大改主幹卻耽誤原本要交的任務；二是事後忘了回報，下次換個對話又踩一次同一個坑，甚至不小心把本機路徑、Email 或內網 IP 貼上公開 GitHub。

`troubleshooting-skills` 是一份**白天前線排錯手冊**與**零依賴 Go 發射器 CLI（`skill-ts`，約 2.32 MB 單一執行檔）**。它把「先完成主任務」和「事後安全回流」拆成清楚的雙路徑：**能現場修好的，開暫存隔離 `git worktree` 修好並拿修補版完成正事，再送出去敏 Draft PR；現場修不動的，先靠繞路方法完成任務，再把實測跑通的繞路法送成 Issue**，而且送單前強制過 `skill-lint --pii` 硬去敏閘門，擋掉任何可能外洩的敏感資訊。

**目錄**：[它能幫你做什麼](#它能幫你做什麼) · [雙路徑運作架構](#雙路徑運作架構) · [實測效能與安全防線](#實測效能與安全防線) · [CLI 常用指令](#cli-常用指令) · [檔案結構](#檔案結構) · [安裝與設定](#安裝與設定) · [版本演進](CHANGELOG.md)

---

## 它能幫你做什麼

| 現場遇到的狀況 | 它怎麼幫你收斂 |
|---|---|
| 某個公開 Skill 的指令或判斷條件有明顯小 Bug | 開系統暫存 `git worktree`（絕不碰 `main` 與正式 `bin/`），修好重編暫用版立刻把正事跑完，再送出附實戰心得的 `agent-patch` Draft PR |
| 現場沒時間改或當下缺乏目標環境編譯工具 | 先用安全繞路方法把主任務安全交件，再把親測跑通的指令／腳本去敏整理成 `agent-feedback` Issue，交給夜間演進流程內建 |
| 擔心寫中文長文在終端機亂碼、或草稿不小心帶到個資 | 所有草稿透過 `--body-file` 強制驗證 UTF-8 與 LF 換行，送單前先由 `skill-lint --pii` 硬閘門掃描標題與內文，攔截失敗即刻中止 |
| 工作區同時混放公開工具、私有腳本與外部套件 | `skill-ts repos` 依設定與 `gh` 公開狀態自動過濾，只鎖定你有權發單的公開自研倉庫，自動排除私有倉庫 |

---

## 雙路徑運作架構

在三本核心手冊的分工中，`designing-skills` 負責設計規範與 CI 紅線、`dreaming-skills` 負責夜間批次消化與合併發版，而 `troubleshooting-skills` 專注於**白天前線當下止血與安全遞單**：

![troubleshooting-skills 白天前線排錯與安全回流流程](docs/diagrams/architecture-zh.png)

> 本架構流程圖由原生 Go 繪圖工具 `actflow` 依宣告式 YAML 編譯產生（[查看純向量 SVG](docs/diagrams/architecture-zh.svg) · [YAML 流程定義](docs/diagrams/architecture-zh.yaml)）。

### 為什麼交給 `skill-ts` 發射而不是直接下 `gh`

- **完全隔離主幹與正式執行檔**：`worktree open` 一律在系統暫存目錄建立 `skill-ts-<skill>-*` 工作樹與 `ts/<skill>-<timestamp>` 分支，避免白天急修弄髒工作區 `main`。
- **防呆前置檢查**：`skill-ts pr` 在推送前會先驗證工作樹通過 `skill-lint` 基本檢核、確認分支至少領先基準分支 1 個 commit，才會執行 `git push` 與建單。
- **跨平台 UTF-8 潔淨與雙檔分離**：讀檔自動剝除 UTF-8 BOM、拒絕非法位元組並正規化 CRLF 為 LF；掃描檔會將 `title + body` 合併送進 `skill-lint --pii`，而最終送給 `gh` 的暫存檔只保留純淨內文。
- **沉默單行回報**：所有前置驗證通過後直接送單並輸出單行結果（例如 `[skill-ts] PR created (draft): ...`），不額外打斷對話問確認。

---

## 實測效能與安全防線

所有核心規則均於 `src/` 以 `-race` 競態偵測與真實 `git worktree`／stub `skill-lint`／stub `gh` 整合測試鎖定，並在無對話記憶的獨立代理環境完成雙模型實測驗證（紀錄存於 [evals/eval-record.json](evals/eval-record.json)）。

### Go 微基準測試（Micro-Benchmarks）

實測環境：Intel Core i7-14700F, Windows amd64, Go 1.24（可於 `src/` 執行 `go test -run=NONE -bench=Benchmark -benchmem -count=3 .` 重現）：

| Benchmark 項目 | 測試負載 | 單次耗時 | 記憶體配置 |
|---|---|---|---|
| `BenchmarkParseGitHubRemote` | SSH / HTTPS / 混合 Git 遠端 URL 解析 | **~30.3 ns/op** | 24 B/op（0 allocs/op） |
| `BenchmarkValidateAndNormalizeBody` | UTF-8 BOM 剝除＋驗證＋CRLF 轉 LF（約 6.4 KB 含中文） | **~30.5 us/op**（~209 MB/s） | 20.5 KB/op（7 allocs/op） |
| `BenchmarkDiscoverReposOffline` | 5 個工作區倉庫之離線自動掃描與 `SKILL.md` 解析 | **~460 us/op** | 18.2 KB/op（120 allocs/op） |
| 編譯後二進位大小（`-ldflags "-s -w"`） | Windows amd64 零依賴單一執行檔 | **2.32 MB** | — |

---

## CLI 常用指令

所有子命令皆可將旗標放在位置參數前後，支援 `--json` 輸出結構化結果與 `--dry-run` 本地預檢：

```bash
# 1. 探索工作區內有公開 GitHub 倉庫的自研 Skill
skill-ts repos --json
skill-ts repos --root /path/to/workspace --offline --json

# 2. 路徑 A：建立與清理系統暫存隔離 worktree
skill-ts worktree open parsing-sessions --json
skill-ts worktree close parsing-sessions --path /tmp/skill-ts-parsing-sessions-xxx --delete-branch

# 3. 路徑 A：送出去敏 Draft PR（預設貼上 agent-patch 標籤）
skill-ts pr parsing-sessions \
  --title "fix: handle trailing flags after positional args" \
  --body-file pr-draft.md \
  --head ts/parsing-sessions-20261214 \
  --worktree /tmp/skill-ts-parsing-sessions-xxx

# 4. 路徑 B：送出去敏 Issue＋實測繞路法（預設貼上 agent-feedback 標籤）
skill-ts issue parsing-sessions \
  --title "feedback: workaround for long Chinese snippets" \
  --body-file issue-draft.md

# 本地乾跑測試（只執行 UTF-8、PII 硬閘門與分支超前檢查，不推送不建單）
skill-ts issue parsing-sessions --title "test" --body-file issue-draft.md --dry-run

# 查看版本
skill-ts --version
```

完整規範、四段式 Draft PR 內文結構與結束碼說明請見 [SKILL.md](SKILL.md)。

---

## 檔案結構

```text
troubleshooting-skills/
├── AGENTS.md              本技能的職責邊界與工程紅線
├── README.md              繁體中文說明文件
├── README.en.md           English documentation
├── CHANGELOG.md           版本變更紀錄
├── LICENSE                MIT License
├── SKILL.md               雙路徑白天前線排錯手冊與 skill-ts 規範
├── .github/workflows/     Ubuntu + Windows CI（含四平台編譯與 skill-hygiene）與 Release
├── docs/diagrams/         actflow 編譯之中英文純向量架構流程圖（YAML / SVG / 2x PNG）
├── src/                   零依賴 Go 核心 CLI（skill-ts）、-race 測試與基準測試
└── evals/                 評測案例（evals.json）與雙模型 Fresh Eval 實測紀錄（eval-record.json）
```

---

## 安裝與設定

### 方式一：從 GitHub Releases 下載執行檔並加入 `PATH`（免安裝 Go）

1. 前往 [Releases](https://github.com/AcaiHi/troubleshooting-skills/releases) 下載對應作業系統的二進位檔，重新命名為 `skill-ts`（Windows 為 `skill-ts.exe`），放入已在系統 `PATH` 中的目錄（例如 `~/.local/bin` 或 `%USERPROFILE%\bin`），並確認 `skill-ts --version` 與 `skill-lint --version`、`gh --version` 皆可執行。
2. 將此 skill 放進你的 Agent 技能目錄（例如 `~/.claude/skills/troubleshooting-skills`）：
   ```bash
   git clone https://github.com/AcaiHi/troubleshooting-skills.git ~/.claude/skills/troubleshooting-skills
   ```

### 方式二：從原始碼編譯並安裝至 `PATH`（需 Go 1.24+）

```bash
git clone https://github.com/AcaiHi/troubleshooting-skills.git ~/.claude/skills/troubleshooting-skills
cd ~/.claude/skills/troubleshooting-skills/src
go build -ldflags "-s -w -X main.version=v1.0.0" -o "$(go env GOPATH)/bin/skill-ts" .
```

### 選用設定檔（跨目錄執行 `skill-ts`）

若常從專案外執行 `skill-ts`，可透過環境變數 `SKILL_TS_WORKSPACE`／`SKILL_TS_OWNER`，或在使用者設定目錄建立 `skill-ts/config.json`（亦可由 `SKILL_TS_CONFIG` 指定路徑）：

```json
{
  "workspace_root": "/path/to/your/workspace",
  "owner": "YourGitHubUsername"
}
```
