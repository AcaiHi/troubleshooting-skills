---
name: troubleshooting-skills
description: Daytime front-line troubleshooting manual and Go emitter CLI (skill-ts) for self-developed open-source skills. Enforces the dual-path iron law: Path A fixes the skill in an isolated temp git worktree, finishes the user task with the fixed build, and submits a PII-sanitized Draft PR (agent-patch); Path B finishes the user task via a verified workaround and submits a PII-sanitized Issue (agent-feedback). Trigger when a self-developed public skill fails, hits a bug, or needs a workaround during live work, or when running `skill-ts repos`, `worktree`, `issue`, or `pr`. Not for authoring new skills or CI design (use designing-skills), nor for nightly multi-repo review and merges (use dreaming-skills).
---

# 白天前線 Skill 排錯與安全回流手冊（`skill-ts`）

使用有公開 GitHub 倉庫的自研 Skill 遇到 Bug、卡點或文件過期時，依本手冊就地止血、完成當下主任務，並透過原生 Go 單檔工具 `skill-ts`（假設已安裝於系統 `PATH`）自動去敏回流。

## 執行前硬性檢查

1. 先執行 `skill-ts repos --json` 確認該 Skill 屬於有公開 GitHub 倉庫的自研開源 Skill（工具會自動排除私有倉庫、外部第三方 Skill 與無倉庫目錄；若不在清單內，勿強行送單）。
2. 所有送往 GitHub 的標題與內文草稿**必須先寫成 UTF-8 `.md` 檔**再透過 `--body-file` 傳入，嚴禁在命令列參數直接塞入多行中文。
3. 兩條路徑都要把使用者的主任務安全做完，**絕不空手發廢單**；送單成功後僅依 `skill-ts` 單行結果收尾，**不要打斷使用者詢問是否送出 PR 或 Issue**。

## 雙路徑交付鐵律

```text
任務清單：
- [ ] 1. 以 skill-ts repos --json 確認目標屬公開自研 Skill
- [ ] 2. 判定走路徑 A（可就地修復並實測）或路徑 B（先繞路完成任務）
- [ ] 3. 確實拿修好版或繞路法跑完原本的主任務，取得實戰驗證結果
- [ ] 4. 撰寫去敏 UTF-8 .md 草稿並呼叫 skill-ts pr / issue（自動過 skill-lint --pii）
- [ ] 5. 若走路徑 A，清理暫存 worktree（skill-ts worktree close ... --delete-branch）
```

### 路徑 A：在隔離暫存 Worktree 修好 Skill（送出 `agent-patch` Draft PR）

適用情境：問題明確、可於短時間修復並就地驗證，不影響使用者當下交付進度。

1. **開啟隔離暫存 Worktree**（建於系統暫存目錄，絕不碰 `main` 與正式 `bin/`）：
   ```bash
   skill-ts worktree open <skill> --json
   ```
2. **修補與編譯暫用版**：於回傳的 `worktree_path` 內修改原始碼或 `SKILL.md`；若有 Go CLI，在該暫存目錄編譯暫用執行檔（不可覆蓋正式環境 `PATH` 二進位檔），**立刻拿暫用修補版完成原本的主任務**。
3. **在 Worktree 提交修正**：切入 `worktree_path` 跑測試並 `git commit`（嚴禁加入 `Co-Authored-By` 或 Emoji）。
4. **撰寫 Draft PR 草稿並送出**：將自然敘事草稿存成 UTF-8 `.md` 檔，內文必須包含以下四段：
   - **真實案例**：當下執行什麼主任務、遇到哪個具體失敗現象或錯誤訊息（已移除本機路徑與隱私資訊）。
   - **解決方案**：修改了哪個檔案與核心邏輯、補了什麼邊界檢查或測試。
   - **實戰效果與心得感想**：拿修補後的暫用版實際跑完主任務的真實效果與觀察。
   - **待夜間做夢補齊清單**：標記尚待夜間審查補充的項目（例如跨平台回歸測試、雙語文件或 Fresh Eval）。
   送出 Draft PR（預設貼上 `agent-patch` 標籤、自動先跑 `skill-lint --pii` 與 worktree 檢查，並主動 `git push` 分支）：
   ```bash
   skill-ts pr <skill> --title "fix: <簡潔去敏標題>" --body-file <draft.md> --head <branch> --worktree <wt-dir>
   ```
5. **清理暫存 Worktree**（保留已推送的遠端分支供審查）：
   ```bash
   skill-ts worktree close <skill> --path <wt-dir> --delete-branch
   ```

### 路徑 B：現場先繞路完成主任務（送出 `agent-feedback` Issue）

適用情境：現場修不動、缺乏目標環境編譯工具（例如僅在純遠端容器），或改動涉及高風險核心需要完整設計與審查。

1. **先用繞路方法完成主任務**：改用安全的替代指令、參數調整或一次性命令列腳本完成使用者交辦的任務，並**親自確認該繞路法確實跑通**。
2. **撰寫 Issue 草稿並送出**：將去敏草稿存成 UTF-8 `.md` 檔，內文必須包含：
   - **問題現象與觸發條件**：不洩漏本機路徑與隱私詞彙的最小重現描述。
   - **已實測有效的可交付繞路法**：完整、可直接複製執行的替代步驟、指令或精簡腳本，讓後續維護流程能直接把這套繞路邏輯正式內建進 Skill。
   - **建議內建方向**：簡述該補強哪個參數、防護檢查或文件段落。
   送出 Issue（預設貼上 `agent-feedback` 標籤、強制通過 `skill-lint --pii` 硬閘門）：
   ```bash
   skill-ts issue <skill> --title "feedback: <簡潔去敏標題>" --body-file <draft.md>
   ```

## `skill-ts` CLI 速查表

| 子命令 | 用途 | 常用旗標 |
|---|---|---|
| `skill-ts repos` | 掃描工作區並列出有公開 GitHub 倉庫的自研 Skill | `--root <dir>`、`--owner <gh-owner>`、`--offline`、`--json` |
| `skill-ts worktree open <skill>` | 在系統暫存目錄建立隔離分支與 worktree | `--root <dir>`、`--branch <name>`、`--json` |
| `skill-ts worktree close <skill>` | 移除暫存 worktree 並清理鎖定 | `--path <wt-dir>`（必填）、`--delete-branch`、`--root <dir>` |
| `skill-ts issue <skill>` | UTF-8 驗證＋`skill-lint --pii` 硬去敏後建立 Issue | `--title`、`--body-file`、`--label`（預設 `agent-feedback`）、`--dry-run`、`--json` |
| `skill-ts pr <skill>` | PII 去敏＋worktree 檢查＋ahead 檢查＋push＋建 Draft PR | `--title`、`--body-file`、`--head`、`--base main`、`--worktree`、`--ready`、`--dry-run` |
| `skill-ts version` | 顯示編譯版本號 | `--version`、`-v` |

### 結束碼契約

- `0`：成功完成（或 `--dry-run` 通過所有閘門）。
- `1`：硬去敏閘門擋下（Email、電話、本機絕對路徑、私有 IP 或 `banned_terms`）、Worktree 零超前提交，或 `git` / `gh` 操作失敗。遇到 exit `1` 時請依 `stderr` 提示修正草稿去敏後重試，**絕對不要繞過 `skill-ts` 直接呼叫 `gh`**。
- `2`：參數錯誤、非合法 UTF-8 檔案、未知或私有 Skill，或 `PATH` 缺少 `skill-lint` / `git` / `gh`。
