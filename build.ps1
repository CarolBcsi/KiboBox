param([switch]$Release)

$ErrorActionPreference = 'Stop'
$projectPath = $PSScriptRoot
$buildPath = Join-Path $projectPath 'build'
$stageName = '.mygo-' + [guid]::NewGuid().ToString('N')
$stagePath = Join-Path $buildPath $stageName

function Remove-MyGoStages {
    Get-ChildItem -LiteralPath $buildPath -Force -Directory -Filter '.mygo-*' -ErrorAction SilentlyContinue |
        ForEach-Object {
            try {
                $candidate = Get-Item -LiteralPath $_.FullName -Force
                $parent = (Resolve-Path -LiteralPath $buildPath).ProviderPath
                if ($candidate.Parent.FullName -eq $parent -and
                    -not ($candidate.Attributes -band [System.IO.FileAttributes]::ReparsePoint)) {
                    Remove-Item -LiteralPath $candidate.FullName -Recurse -Force -ErrorAction Stop
                }
            } catch {
                Write-Warning "无法清理构建临时目录 $($_.Exception.Message)"
            }
        }
}

# 上一次构建被中断时可能留下 .mygo-* 临时目录，开始前先清掉。
Remove-MyGoStages

Push-Location -LiteralPath $projectPath
try {
    # 版本号 + 构建日期写进 assets/data/version.json，供原生窗口显示并用于更新比较。
    $meta = Get-Content -LiteralPath (Join-Path $projectPath 'mygo.json') -Raw -Encoding UTF8 | ConvertFrom-Json
    $history = Get-Content -LiteralPath (Join-Path $projectPath 'CHANGELOG.md') -Raw -Encoding UTF8
    $entries = [regex]::Matches($history, '(?ms)^## (?<version>\d+\.\d+\.\d+(?:\.[1-9]\d*)?) · \d{8}[ \t]*\r?\n(?<notes>.*?)(?=^## |\z)')
    $notes = ''
    foreach ($entry in $entries) {
        if ($entry.Groups['version'].Value -eq $meta.version) {
            $notes = $entry.Groups['notes'].Value.Trim()
            break
        }
    }
    if ($Release -and (!$notes -or $entries[0].Groups['version'].Value -ne $meta.version)) {
        throw "请在 CHANGELOG.md 顶部写入 $($meta.version) 的发布说明。"
    }
    $buildDate = Get-Date -Format 'yyyyMMdd'
    # 构建序号只在实际发版（-Release）时递增；本地 ./build.ps1 验证编译沿用当前编号，
    # 避免「本地 build 一次 + 发版 build 一次」让同一版本占两个号（b 号翻倍）。
    # 计数按「版本 + 日期」分组：换新版本或换日期都从 b1 重新计数。
    # 计数写回推迟到编译成功之后，连 -Release 中途失败都不会白占一个号。
    $counterPath = Join-Path $buildPath 'build-counter.json'
    $currentCount = 0
    if (Test-Path -LiteralPath $counterPath) {
        try {
            $candidate = Get-Content -LiteralPath $counterPath -Raw -Encoding UTF8 | ConvertFrom-Json
            if ($candidate.date -eq $buildDate -and $candidate.version -eq $meta.version -and [int]$candidate.count -ge 0) {
                $currentCount = [int]$candidate.count
            }
        } catch {
            Write-Warning "读取构建计数失败，从 b1 重新开始：$($_.Exception.Message)"
        }
    }
    if ($Release) {
        $buildNumber = $currentCount + 1
    } else {
        $buildNumber = [Math]::Max(1, $currentCount)
    }
    $buildLabel = "${buildDate}b${buildNumber}"
    # 精确到秒的 UTC 构建时间，供静默更新比较新旧版本（本地重建的包不会被旧版覆盖）。
    $builtAt = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
    $payload = [ordered]@{
        version     = $meta.version
        build       = $buildLabel
        buildNumber = $buildNumber
        builtAt     = $builtAt
        display     = "$($meta.version) · $buildLabel"
    } | ConvertTo-Json
    $versionPath = Join-Path $projectPath 'assets/data/version.json'
    [System.IO.File]::WriteAllText($versionPath, $payload, (New-Object System.Text.UTF8Encoding($false)))
    Write-Host "Version: $($meta.version) · $buildLabel"

    $arch = go env GOARCH
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    $outputPath = Join-Path $buildPath 'KogyokuBox.exe'
    $legacyPath = Join-Path $buildPath "mygo/windows-$arch/KogyokuBox.exe"
    $compiledPath = Join-Path $stagePath "windows-$arch/KogyokuBox.exe"
    Get-Process -Name KogyokuBox -ErrorAction SilentlyContinue |
        Where-Object { $_.Path -in @($outputPath, $legacyPath) } |
        ForEach-Object {
            Stop-Process -InputObject $_ -Force
            $_.WaitForExit()
        }
    # Windows PowerShell 5.1 会把原生命令写往 stderr 的进度当成终止错误，
    # 而 mygo 的构建输出走 stderr，这里只以退出码判断成败。
    $nativePreference = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    go tool mygo build -platform "windows/$arch" -skip-installer -o "build/$stageName"
    $buildExit = $LASTEXITCODE
    $ErrorActionPreference = $nativePreference
    if ($buildExit -ne 0) { exit $buildExit }
    Copy-Item -LiteralPath $compiledPath -Destination $outputPath -Force

    # 编译成功后才写回计数（仅发版）：任何提前 exit 都不会白占 b 号，下次重发仍用同一编号。
    if ($Release) {
        $counterPayload = [ordered]@{ date = $buildDate; version = $meta.version; count = $buildNumber } | ConvertTo-Json
        [System.IO.File]::WriteAllText($counterPath, $counterPayload, (New-Object System.Text.UTF8Encoding($false)))
    }

    # 生成 build/latest.json：随 Release 一起上传。客户端读
    # releases/latest/download/latest.json，走 CDN 不占用 api.github.com 的 60 次/小时配额。
    $exeInfo = Get-Item -LiteralPath $outputPath
    $sha = (Get-FileHash -Algorithm SHA256 -LiteralPath $outputPath).Hash.ToLower()
    $manifest = [ordered]@{
        version     = $meta.version
        build       = $buildLabel
        buildNumber = $buildNumber
        builtAt     = $builtAt
        assetName   = 'KogyokuBox.exe'
        size        = $exeInfo.Length
        sha256      = $sha
        notes       = $notes
        mirrors     = @(
            'https://cdn.gh-proxy.org/',
            'https://edgeone.gh-proxy.org/',
            'https://hk.gh-proxy.org/',
            'https://gh-proxy.org/',
            'https://ghfast.top/'
        )
    } | ConvertTo-Json -Depth 3
    $manifestPath = Join-Path $buildPath 'latest.json'
    [System.IO.File]::WriteAllText($manifestPath, $manifest, (New-Object System.Text.UTF8Encoding($false)))
    $releaseNotesPath = Join-Path $buildPath 'release-notes.md'
    # Release 正文顶部的版本日期跟随本次构建日，避免沿用 CHANGELOG 里首次撰写时的旧日期。
    # 只替换顶部第一条，历史版本日期保留原样；用 Match + Substring 明确控制，避免
    # Regex.Replace 的第 4 个参数被 PowerShell 当成 RegexOptions 而改掉全部标题。
    $dateMatch = [regex]::Match($history, '(?m)^(## \d+\.\d+\.\d+(?:\.[1-9]\d*)? · )\d{8}')
    if ($dateMatch.Success) {
        $releaseNotes = $history.Substring(0, $dateMatch.Index) +
            $dateMatch.Groups[1].Value + $buildDate +
            $history.Substring($dateMatch.Index + $dateMatch.Length)
    } else {
        $releaseNotes = $history
    }
    # 历史版本收进可折叠区块（兼容历史四段条目如 0.5.4.1），Release 正文默认只展开当前版本，避免越攒越长。
    $versionHeads = [regex]::Matches($releaseNotes, '(?m)^## \d+\.\d+\.\d+(?:\.[1-9]\d*)? · \d{8}')
    if ($versionHeads.Count -gt 1) {
        $foldAt = $versionHeads[1].Index
        $head = $releaseNotes.Substring(0, $foldAt).TrimEnd()
        $tail = $releaseNotes.Substring($foldAt).TrimEnd()
        $nl = [Environment]::NewLine
        $releaseNotes = $head + $nl + $nl +
            '<details>' + $nl +
            '<summary>展开查看历史版本更新日志</summary>' + $nl + $nl +
            $tail + $nl + $nl +
            '</details>'
    }
    [System.IO.File]::WriteAllText($releaseNotesPath, $releaseNotes.TrimEnd() + [Environment]::NewLine, (New-Object System.Text.UTF8Encoding($false)))
    Write-Host "Manifest: build/latest.json  $($exeInfo.Length) bytes  $($sha.Substring(0,12))..."
}
finally {
    Pop-Location
    if (Test-Path -LiteralPath $stagePath -PathType Container) {
        $resolvedStage = Get-Item -LiteralPath $stagePath -Force
        $resolvedBuild = (Resolve-Path -LiteralPath $buildPath).ProviderPath
        if ($resolvedStage.Parent.FullName -eq $resolvedBuild -and
            $resolvedStage.Name -eq $stageName -and
            -not ($resolvedStage.Attributes -band [System.IO.FileAttributes]::ReparsePoint)) {
            Remove-Item -LiteralPath $resolvedStage.FullName -Recurse -Force
        }
    }
    # 构建中断或历史遗留的临时目录也一并清掉，build 目录只留最终产物。
    Remove-MyGoStages
}
