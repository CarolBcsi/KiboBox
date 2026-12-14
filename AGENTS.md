# 小玉工具箱 · 开发约定与构建校验

## 1. 语言与版本控制
- 所有回复、注释、commit message 均使用**简体中文**。
- 未经用户明确要求，只做本地 `git commit`，**不要执行 `git push`**。

## 2. 项目结构与核心数据流
- 纯 Go + MyGo（`github.com/egoist/mygo`）原生桌面端，无外部前端打包或图表依赖；自定义矢量绘制直接使用 `Draw(func(p *ui.Painter, r ui.Rect))`。
- 包职责：
  - `internal/data/`：静态配置与快照结构（`NativeInventory`、`NativeWeekly`、`NativeCurrencies` 等）。
  - `internal/config/`：`UserSettings`，持久化于 `%LOCALAPPDATA%\KogyokuBox\settings.json`。
  - `internal/plugin/`：与 `KogyokuPetPlugin` 通信、读写快照缓存，以及 `mergePartialInventory` 增量合并。
  - `internal/app/`：界面与交互状态；启动恢复在 `app_data_bind.go`（`loadLocalData`）。

## 3. 游戏数据与业务约定
- **货币采集（插件侧 `../KogyokuBox-Plugin/mods/kogyoku.petbridge/stages_items.lua`）**：
  - 统一通过 `L_PlayerStore:getCurrencyNum(cid)` 读取：`1` 秘虹晶、`2` 尤尼、`3` 原初之流、`103` 家园币（闪亮的硬币）、`104` 周本剩余次数、`411` 晶钥石、`412` 异辉晶钥石、`901` 星虹、`2001` 共鸣晶珀。
  - **星虹只取 `901`**（`901` 与 `902` 返回同一份镜像值，切勿相加）。
  - 背包常规道具（如 `501000` 纯粹忆痕、`501001` 璀璨忆痕、`501002` 析光忆痕）已由 `C_BagMgr:getAllItem()` 自动收入 `inventory.items`，无需重复采。
  - 新增 `partial_status` 状态段时，必须同步更新 `internal/plugin/pet_plugin.go` 的 `mergePartialInventory` 与 `internal/app/ui_plugins.go` 的增量合并逻辑，否则会被轻量状态包冲掉。
- **周期刷新时间**：
  - 轮换深渊（14 天周期）与稀有奇波（周一/周四）均为 **04:00** 刷新；
  - **本周出售硬币上限**（家园交易站）为 **周一 00:00** 刷新。
- **多服与 UID**：
  - 国服、国际服/繁中均使用 `AzurPromilia.exe` + `xinput1_4.dll`（按安装目录区分）；日服使用 `AzurPromiliaJP.exe` + `xinput1_3.dll`。
  - `player_uid` 编码本身已包含区服信息，跨服唯一。
- **UI 与持久化**：
  - 胶囊切换动效优先复用 `craftChip` / `selectionPill`（`selectionPillMotion`）。
  - 需跨重启保留的界面偏好/选择（如 `HeroPortraitAlt`、`RareKiboBaselines`）写入 `config.UserSettings` 并在 `loadLocalData()` 恢复。
- **静态资源与脚本同步**：
  - `assets/data/crafting.json` 由 `tools/fetch-crafting.ps1` 生成（已过滤 `闪亮奇珍` 标签）；调整配方或分类过滤规则时需同步改脚本，避免重抓带回。
  - `zh-cn-dict.json.gz`、`homestead_data.json.gz` 等为 gzip 压缩 JSON，检索词条时需解压读取。

## 4. 构建与测试校验
- **单元测试**：
  - 改动后至少运行相关包的 `go test`（例如 `go test ./internal/data ./internal/plugin ./internal/app` 或定向 `-run` 覆盖改动用例）。
  - 涉及 `settings.json` 读写的测试务必设置 `t.Setenv("LOCALAPPDATA", t.TempDir())`，避免污染本机配置。
  - **`ui.NewTester` 常见坑**：`tt.Click(...)` 查找的是 `.Label(...)` 或可见文本，**不是 `.Key(...)`**；切换带物理动画的胶囊/弹窗（`selectionPillMotion` / `DialogBase`）后需调用 `tt.Advance(...)` + `tt.Frame()` 待动画收敛，再做后续点击或位置断言。
- **本地打包与发版红线**：
  - 本地验证编译运行 `.\build.ps1`（**不要加 `-Release`**，也**不要在日常开发误跑 `publish.ps1`**，后者会推送标签并清理旧 GitHub Release），产物输出到 `build\KogyokuBox.exe`。
  - 编译前先结束运行中的 `KogyokuBox`、`KogyokuPetPlugin` 进程；编译成功后拉起 `build\KogyokuBox.exe` 并确认进程正常启动。
  - 仅在明确准备发版时才按 `RELEASING.md` 同步更新 `mygo.json`、`internal/app/app.go` 版本号与 `CHANGELOG.md`；**小玉工具箱本体与插件统一采用纯数字三段/四段式版本号**：大型更新（如框架切换、新增顶部 Tab、新增全局核心胶囊）第 2 位 `+1`（`0.6.0`），常规功能更新第 3 位 `+1`（3 段 `x.y.z`），纯修复追加第 4 位（4 段 `x.y.z.p`，如 `0.5.4.1`）。
- **插件热重载与版本号（无需重启游戏）**：
  - 在 `../KogyokuBox-Plugin` 跑通 `go test ./...` 后，将更新后的 Lua 文件同步至 `%LOCALAPPDATA%\KogyokuBox\plugins\pets\live\runtime\mods\kogyoku.petbridge\`，再将 `live\runtime\enabled.ini` 中 `kogyoku.petbridge=1` 暂改为 `0` 等待 >0.5s 后改回 `1`，即可触发 `bootstrap.lua` 热重载。
  - **插件版本号规范**（详见 `../KogyokuBox-Plugin/AGENTS.md`）：当前基线为 `0.1.1`，采用同一套纯数字三段/四段式——**3 段（`x.y.z`，如 `0.1.2`）为功能更新版本**，**4 段（`x.y.z.p`，如 `0.1.1.1`、`0.1.1.2`）为修复版本**；打包时同步更新 `manifest.json` 与 `CHANGELOG.md`。
