# 从本地 CN 游戏表导出 NPC 商店静态兜底目录（家园币 103 与 尤尼 2），供自动购买模组首次离线展示。
param(
    [string]$TablesDir = 'D:\WindowsDev\蓝色星原数据\AzurPromiliaData\CN\tables',
    [string]$OutPath = (Join-Path $PSScriptRoot '..\assets\data\shops.json')
)

$ErrorActionPreference = 'Stop'

function Read-GameTable($name) {
    $path = Join-Path $TablesDir $name
    if (-not (Test-Path -LiteralPath $path)) {
        throw "找不到数据表：$path"
    }
    $doc = Get-Content -Raw -LiteralPath $path -Encoding UTF8 | ConvertFrom-Json
    $texts = @{}
    if ($doc.texts -and $doc.texts.'zh-CN') {
        foreach ($prop in $doc.texts.'zh-CN'.PSObject.Properties) {
            $texts[$prop.Name] = [string]$prop.Value
        }
    }
    return @{ Rows = $doc.rows; Texts = $texts }
}

$groupsTbl = Read-GameTable 'shop_group.json'
$shopsTbl = Read-GameTable 'shop.json'
$goodsTbl = Read-GameTable 'goods.json'
$curTbl = Read-GameTable 'currency.json'

$shopMap = @{}
foreach ($r in $shopsTbl.Rows) { $shopMap[[int]$r.shopId] = $r }
$goodsMap = @{}
foreach ($r in $goodsTbl.Rows) { $goodsMap[[int]$r.goodsId] = $r }

$homeCurName = '闪亮的硬币'
$uniCurName = '尤尼'
foreach ($r in $curTbl.Rows) {
    $id = [int]$r.id
    $name = $curTbl.Texts[[string]$r.name]
    if ($id -eq 103 -and $name) { $homeCurName = $name }
    if ($id -eq 2 -and $name) { $uniCurName = $name }
}

$seenShops = New-Object 'System.Collections.Generic.HashSet[int]'
$shopsOut = New-Object 'System.Collections.Generic.List[object]'

foreach ($g in $groupsTbl.Rows) {
    if ($g.isMall -or [int]$g.shopType -ne 2) { continue }
    foreach ($tok in ([string]$g.shopList -split '\|')) {
        $tok = $tok.Trim()
        if ($tok -notmatch '^\d+$') { continue }
        $sid = [int]$tok
        if (-not $seenShops.Add($sid)) { continue }
        $shop = $shopMap[$sid]
        if (-not $shop) { continue }
        $sname = $shopsTbl.Texts[[string]$shop.shopName]
        if (-not $sname) { $sname = [string]$shop._note }
        if (-not $sname) { $sname = "商店 #$sid" }

        $homeGoods = New-Object 'System.Collections.Generic.List[object]'
        $uniGoods = New-Object 'System.Collections.Generic.List[object]'
        $seenGoods = New-Object 'System.Collections.Generic.HashSet[int]'

        foreach ($gt in ([string]$shop.goodsList -split '\|')) {
            $gt = $gt.Trim()
            if ($gt -notmatch '^\d+$') { continue }
            $gid = [int]$gt
            if (-not $seenGoods.Add($gid)) { continue }
            $gd = $goodsMap[$gid]
            if (-not $gd -or $gd.isDelete) { continue }
            $limit = [int]$gd.goodsNum
            if ($limit -le 0) { continue }
            $costs = @(([string]$gd.costId -split '\|') | Where-Object { $_.Trim() -ne '' })
            if ($costs.Count -ne 1) { continue }
            $parts = $costs[0].Trim() -split '#'
            if ($parts.Count -ne 3 -or [int]$parts[0] -ne 10) { continue }
            $cid = [int]$parts[1]
            $price = [int]$parts[2]
            if ($price -lt 0 -or ($cid -ne 103 -and $cid -ne 2)) { continue }
            $gname = $goodsTbl.Texts[[string]$gd.goodsName]
            if (-not $gname) { $gname = "商品 #$gid" }
            $entry = [ordered]@{
                id           = $gid
                name         = $gname
                price        = $price
                currency     = $cid
                limit        = $limit
                refresh_type = [int]$gd.refreshType
            }
            if ($cid -eq 103) { $homeGoods.Add($entry) } else { $uniGoods.Add($entry) }
        }

        if ($homeGoods.Count -gt 0) {
            $shopsOut.Add([ordered]@{
                id    = $sid
                tab   = 'home'
                name  = $sname
                goods = $homeGoods
            })
        }
        if ($uniGoods.Count -gt 0) {
            $shopsOut.Add([ordered]@{
                id    = $sid
                tab   = 'uni'
                name  = $sname
                goods = $uniGoods
            })
        }
    }
}

$doc = [ordered]@{
    schema     = 1
    currencies = [ordered]@{
        home = $homeCurName
        uni  = $uniCurName
    }
    shops      = $shopsOut
}

$json = $doc | ConvertTo-Json -Depth 6
$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
$resolvedOut = [System.IO.Path]::GetFullPath($OutPath)
[System.IO.Directory]::CreateDirectory([System.IO.Path]::GetDirectoryName($resolvedOut)) | Out-Null
[System.IO.File]::WriteAllText($resolvedOut, $json + "`n", $utf8NoBom)
Write-Output "Wrote $resolvedOut ($($shopsOut.Count) shops)"
