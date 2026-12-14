# 小玉工具箱发版流程

每次正式发版会创建带版本号与构建日期的 GitHub Release（标签格式 `v<version>-<YYYYMMDD>b<N>`，例如 `v0.5.2-20261211b2`），并自动**只保留当前这一个 Release**，旧 Release 及其标签会一并删除。同一天同一版本重复发版时 `b` 后面的构建序号会递增（`b1`、`b2`……），换版本或换日期后都从 `b1` 重新计数；该序号会同时写进窗口标题、`version.json` 和 `latest.json`，也会体现在 Release 标题上。**构建序号只在正式发版（`publish.ps1`）时递增，本地 `./build.ps1` 验证编译不占号**（沿用当前编号、不写回计数文件），所以序号反映的就是实际发版次数，不会因为本地多编译一次而翻倍。下载入口和更新器继续使用 [GitHub 的 Latest 地址](https://github.com/kato-megumi-0923/KogyokuBox/releases/latest)。

## 准备版本

**版本号规则（与插件统一）**：采用纯数字三段 / 四段式，按段数与递增位即可判断版本类型：
- **大型更新（第 2 位 `+1`，如 `0.5.4` → `0.6.0`）**：架构/UI 框架切换（如切换 MyGo）、新增顶部主 Tab、新增全局核心入口（如右上角玩家信息胶囊）等里程碑级改动。
- **功能更新版本（3 段，第 3 位 `+1`：`x.y.z`）**：常规功能新增或交互增强（如 `0.5.4` → `0.5.5`；若当前处于修复版 `0.5.4.2`，下次功能更新回到前 3 位 `+1` 为 `0.5.5`）。
- **修复版本（4 段，追加第 4 位：`x.y.z.p`）**：在当前 3 段版本后追加第 4 位从 `1` 开始递增（如 `0.5.4.1`、`0.5.4.2`）。

1. 同步递增 `mygo.json` 和 `internal/app/app.go` 中的版本号。
2. 在 [CHANGELOG.md](CHANGELOG.md) 顶部新增一节，标题格式为 `## 0.5.0 · 20261208`。用短横线写用户可见的变化，保留旧版本条目。该标题里的日期只是占位，发布脚本会自动把顶部这一节的日期替换成实际构建当天（历史版本的日期不动），所以 Release 正文里的更新日志日期每次发版都会跟着更新。Release 正文默认只展开当前版本，历史版本会自动收进一个可展开的折叠区块（CHANGELOG.md 源文件不受影响、始终完整）。
3. 提交改动并推送发版分支。发布脚本会用当前提交构建。

## 发布

安装 GitHub CLI 并用有仓库写入权限的账号执行 `gh auth login`。可以先预览：

```powershell
./publish.ps1 -WhatIf
./publish.ps1
```

脚本将构建 `KogyokuBox.exe`，推送对应版本标签，创建（或更新同日同版本）Release 并上传程序附件与 `latest.json`，将本次 Release 设为 `Latest`；随后删除仓库里其他所有 Release 及其标签，只留下本次发布的一个。旧 KiboBox 预发布也会一并清理。

只需本地构建验证编译时，执行 `./build.ps1`（不加 `-Release`）。它会沿用当前构建编号、不递增计数文件，产物同样是 `build/KogyokuBox.exe`、`build/latest.json` 和 `build/release-notes.md`，但不会让下一次发版的 `b` 号跳号。

## 验证

1. 打开 [Latest 发布页](https://github.com/kato-megumi-0923/KogyokuBox/releases/latest)，确认当前标题、两个附件和更新日志，以及仓库里只保留这一个 Release。
2. 对比 [线上更新清单](https://github.com/kato-megumi-0923/KogyokuBox/releases/latest/download/latest.json) 和本地构建的版本号、文件大小与 SHA-256。刚发布时如果仍读到旧清单，等待 CDN 缓存刷新后复查。
3. 从另一目录运行旧版，检查更新。应用并重启后确认标题显示新版本。更新失败可查 `%LOCALAPPDATA%\KogyokuBox\update\update.log`。

替换附件时如果上传中断，可从同一提交重跑发布。仓库只保留当前 Release，旧 KiboBox 版本不再提供下载。
