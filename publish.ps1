[CmdletBinding(SupportsShouldProcess)]
param()

$ErrorActionPreference = 'Stop'

function Invoke-ReleaseCommand {
    param([string]$Command, [string[]]$CommandArguments)
    # git 会把进度写到 stderr；在 Stop 模式下会被当成异常，这里临时放宽，只认退出码。
    $previous = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    & $Command @CommandArguments
    $code = $LASTEXITCODE
    $ErrorActionPreference = $previous
    if ($code -ne 0) {
        throw "$Command $($CommandArguments -join ' ') 失败（退出码 $code）。"
    }
}

# build.ps1 -Release 会按「版本 + 日期」递增 b1、b2（本地普通 build 不占号）；-WhatIf 不构建，这里只预测下一个编号。
function Get-NextBuildLabel {
    param([string]$BuildPath, [string]$Version)
    $date = Get-Date -Format 'yyyyMMdd'
    $count = 1
    $path = Join-Path $BuildPath 'build-counter.json'
    if (Test-Path -LiteralPath $path) {
        try {
            $counter = Get-Content -LiteralPath $path -Raw -Encoding UTF8 | ConvertFrom-Json
            if ($counter.date -eq $date -and $counter.version -eq $Version -and [int]$counter.count -ge 0) {
                $count = [int]$counter.count + 1
            }
        } catch {
            Write-Warning "读取构建计数失败，按 b1 预览：$($_.Exception.Message)"
        }
    }
    "${date}b${count}"
}

Push-Location -LiteralPath $PSScriptRoot
try {
    # PowerShell 5.1 的 ConvertFrom-Json 会把数组作为一个对象输出，
    # 先落到变量再 @() 展开，避免后续把整组 tagName 当成单个字符串。
    $releaseListJson = Invoke-ReleaseCommand gh @('release', 'list', '--limit', '100', '--json', 'tagName,name,isDraft,isPrerelease,publishedAt,createdAt') |
        ConvertFrom-Json
    $releases = @($releaseListJson)
    $published = @($releases | Where-Object { !$_.isDraft -and !$_.isPrerelease })

    $version = (Get-Content -LiteralPath 'mygo.json' -Raw -Encoding UTF8 | ConvertFrom-Json).version
    if ($version -notmatch '^\d+\.\d+\.\d+(?:\.[1-9]\d*)?$') { throw 'mygo.json 需要有效的发布版本号。' }

    $latestPublished = $published | Sort-Object {
        if ($_.publishedAt) { [datetimeoffset]$_.publishedAt } else { [datetimeoffset]$_.createdAt }
    } -Descending | Select-Object -First 1
    if ($latestPublished -and $latestPublished.name -match '^小玉工具箱 (\d+\.\d+\.\d+(?:\.[1-9]\d*)?)(?: · \d{8}(?:b\d+)?)?$' -and
        [version]$version -lt [version]$Matches[1]) {
        throw "本地版本 $version 低于当前已发布版本 $($Matches[1])。"
    }

    $previewBuild = Get-NextBuildLabel (Join-Path $PSScriptRoot 'build') $version
    $tagName = "v$version-$previewBuild"
    $tagRef = "refs/tags/$tagName"
    if ($releases | Where-Object { $_.tagName -eq $tagName -and ($_.isDraft -or $_.isPrerelease) }) {
        throw "$tagName 已被草稿或预发布占用。"
    }

    $existing = $published | Where-Object { $_.tagName -eq $tagName } | Select-Object -First 1
    if ($existing) {
        $current = Invoke-ReleaseCommand gh @('release', 'view', $tagName, '--json', 'isImmutable') | ConvertFrom-Json
        if ($current.isImmutable) { throw "Release $tagName 不可修改。" }
    }

    if (!$PSCmdlet.ShouldProcess($tagName, "发布小玉工具箱 $version（发布后只保留当前 Release）")) { return }

    if (Invoke-ReleaseCommand git @('status', '--porcelain')) {
        throw '请先提交发版改动，确保 Release 的源码与构建一致。'
    }
    & ./build.ps1 -Release
    if ($LASTEXITCODE -ne 0) { throw '发布构建失败。' }
    $manifest = Get-Content -LiteralPath 'build/latest.json' -Raw -Encoding UTF8 | ConvertFrom-Json
    $title = "小玉工具箱 $($manifest.version) · $($manifest.build)"
    $tagName = "v$($manifest.version)-$($manifest.build)"
    $tagRef = "refs/tags/$tagName"
    $existing = $published | Where-Object { $_.tagName -eq $tagName } | Select-Object -First 1
    if ($existing) {
        $current = Invoke-ReleaseCommand gh @('release', 'view', $tagName, '--json', 'isImmutable') | ConvertFrom-Json
        if ($current.isImmutable) { throw "Release $tagName 不可修改。" }
    }
    $exePath = 'build/KogyokuBox.exe'
    $manifestPath = 'build/latest.json'
    $notesPath = 'build/release-notes.md'

    # 保持该版本 tag 指向本次构建的提交，并用 lease 防止覆盖并发移动的标签。
    $remoteTag = Invoke-ReleaseCommand git @('ls-remote', '--refs', 'origin', $tagRef)
    $expected = ($remoteTag -split '\s+', 2)[0]
    Invoke-ReleaseCommand git @('push', "--force-with-lease=${tagRef}:$expected", 'origin', "HEAD:$tagRef")

    if ($existing) {
        # 清单最后上传。客户端读取到新版本时，可执行文件已经上传完成。
        Invoke-ReleaseCommand gh @('release', 'upload', $tagName, $exePath, '--clobber')
        Invoke-ReleaseCommand gh @('release', 'upload', $tagName, $manifestPath, '--clobber')
        Invoke-ReleaseCommand gh @('release', 'edit', $tagName,
            '--title', $title, '--notes-file', $notesPath, '--latest')
    } else {
        Invoke-ReleaseCommand gh @('release', 'create', $tagName, $exePath, $manifestPath,
            '--verify-tag', '--title', $title, '--notes-file', $notesPath, '--latest')
    }

    # 仓库只保留本次发布的 Release，旧 Release 连同 tag 一起清理。
    # 不按 publishedAt 排序：刚创建的 Release 这一字段可能为空，按时间排会误删当前包。
    $afterListJson = Invoke-ReleaseCommand gh @('release', 'list', '--limit', '100', '--json', 'tagName,isDraft,isPrerelease') |
        ConvertFrom-Json
    $afterReleases = @($afterListJson)
    foreach ($old in $afterReleases) {
        if ($old.tagName -and $old.tagName -ne $tagName) {
            Write-Host "清理旧 Release：$($old.tagName)"
            Invoke-ReleaseCommand gh @('release', 'delete', $old.tagName, '--yes', '--cleanup-tag')
        }
    }

    Invoke-ReleaseCommand gh @('release', 'view', $tagName, '--json', 'url', '--jq', '.url')
}
finally {
    Pop-Location
}
