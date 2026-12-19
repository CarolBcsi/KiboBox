# 抓取家园加工配方：把 homestead_data.json 里所有「物品」类产物，
# 逐个查 promilia.wiki 的物品详情，合并成本地 crafting.json。
#
# 为什么要逐个查：汇总文件里 20 条面粉的材料字段是空的，
# 而详情接口的 productRecipes 才有精确配方；顺带还能拿到
# 获取设施（磨坊/熔炉/共鸣石台…）、道具细类、交易站卖价和所需科技。
#
# 用法：pwsh -File tools\fetch-crafting.ps1

$ErrorActionPreference = "Stop"
Add-Type -AssemblyName System.IO.Compression

$root = Split-Path -Parent $PSScriptRoot
$srcPath = Join-Path $root "assets\data\homestead_data.json"
$srcGzPath = Join-Path $root "assets\data\homestead_data.json.gz"
$outPath = Join-Path $root "assets\data\crafting.json"

if (Test-Path $srcPath) {
  $src = Get-Content $srcPath -Raw | ConvertFrom-Json
} elseif (Test-Path $srcGzPath) {
  $in = [System.IO.File]::OpenRead($srcGzPath)
  try {
    $gz = New-Object System.IO.Compression.GzipStream($in, [System.IO.Compression.CompressionMode]::Decompress)
    $sr = New-Object System.IO.StreamReader($gz)
    try { $src = $sr.ReadToEnd() | ConvertFrom-Json } finally { $sr.Dispose(); $gz.Dispose() }
  } finally { $in.Dispose() }
} else {
  throw "找不到 homestead_data.json 或 homestead_data.json.gz"
}

# 元素微粒在游戏内为「3 个任意其他微粒转化」的动态配方，不消耗单一固定材料，
# 源表 homestead_data 里 outputId 为空且图标指向旧路径，这里显式对齐 crafting.json 的 700~708 映射。
$particleMeta = @{
  "product-160002" = @{ outputId = "700"; image = "/data/craft/700.webp" } # 地元素微粒
  "product-160003" = @{ outputId = "701"; image = "/data/craft/701.webp" } # 水元素微粒
  "product-160004" = @{ outputId = "702"; image = "/data/craft/702.webp" } # 火元素微粒
  "product-160005" = @{ outputId = "703"; image = "/data/craft/703.webp" } # 风元素微粒
  "product-160006" = @{ outputId = "704"; image = "/data/craft/704.webp" } # 冰元素微粒
  "product-160007" = @{ outputId = "705"; image = "/data/craft/705.webp" } # 雷元素微粒
  "product-160008" = @{ outputId = "706"; image = "/data/craft/706.webp" } # 木元素微粒
  "product-160009" = @{ outputId = "707"; image = "/data/craft/707.webp" } # 光元素微粒
  "product-160010" = @{ outputId = "708"; image = "/data/craft/708.webp" } # 暗元素微粒
}

$particleOptions = @{
  "product-160002" = "701x3,702x3,703x3,704x3,705x3,706x3,707x1,708x1"
  "product-160003" = "700x3,702x3,703x3,704x3,705x3,706x3,707x1,708x1"
  "product-160004" = "700x3,701x3,703x3,704x3,705x3,706x3,707x1,708x1"
  "product-160005" = "700x3,701x3,702x3,704x3,705x3,706x3,707x1,708x1"
  "product-160006" = "700x3,701x3,702x3,703x3,705x3,706x3,707x1,708x1"
  "product-160007" = "700x3,701x3,702x3,703x3,704x3,706x3,707x1,708x1"
  "product-160008" = "700x3,701x3,702x3,703x3,704x3,705x3,707x1,708x1"
  "product-160009" = "700x10,701x10,702x10,703x10,704x10,705x10,706x10,708x3"
  "product-160010" = "700x10,701x10,702x10,703x10,704x10,705x10,706x10,707x3"
}
$particleNames = @{ "700" = "地元素微粒"; "701" = "水元素微粒"; "702" = "火元素微粒"; "703" = "风元素微粒"; "704" = "冰元素微粒"; "705" = "雷元素微粒"; "706" = "木元素微粒"; "707" = "光元素微粒"; "708" = "暗元素微粒" }

$existingById = @{}
if (Test-Path $outPath) {
  try {
    $prevCraft = Get-Content $outPath -Raw | ConvertFrom-Json
    foreach ($it in @($prevCraft.items)) {
      if ($it -and $it.id) { $existingById[[string]$it.id] = $it }
    }
  } catch {}
}

$furnaceProductIds = @(
  "product-160002", # 地元素微粒
  "product-160003", # 水元素微粒
  "product-160004", # 火元素微粒
  "product-160005", # 风元素微粒
  "product-160006", # 冰元素微粒
  "product-160007", # 雷元素微粒
  "product-160008", # 木元素微粒
  "product-160009", # 光元素微粒
  "product-160010", # 暗元素微粒
  "product-301001", # 硬木
  "product-303001", # 闪锡矿
  "product-303002", # 镜铁矿
  "product-303003", # 空铁矿
  "product-303004", # 细碎的星结之辉
  "product-305001", # 坚岩
  "product-307001"  # 完整的兽皮
)

# 设施归属覆盖表：
# - 盐的 wiki“获取方式”只写了商店购买（呱呱小铺），但配方（尘石×3 → 盐）在磨坊制作；
# - 任务道具的 wiki 详情不再返回“获取方式”，按配方固定归属；
# - 玻璃镜片没有常驻制作建筑（任务剧情临时配方），设施留空。
$facilityOverrides = @{
  "product-400701" = @("磨坊")
  "product-1800003" = @("炼金台")
  "product-1800004" = @("工作台", "工作室")
  "product-1800005" = @("工作台", "工作室")
  "product-1800006" = @("工作台", "工作室")
  "product-1800008" = @("工作台", "工作室")
  "product-1800001" = @()
}

$products = $src.products | Where-Object { $_.outputType -eq "物品" -or ($furnaceProductIds -contains [string]$_.id) }
Write-Host "目标加工产物：$($products.Count) 条"

function Get-ItemDetail([string]$id) {
  $tmp = Join-Path $env:TEMP "craft-detail-$id.json.gz"
  Invoke-WebRequest -Uri "https://promilia.wiki/content/v2/details/items/$id.json.gz" `
    -Headers @{ "User-Agent" = "Mozilla/5.0 KogyokuBox/0.1 (+crafting)" } `
    -OutFile $tmp -TimeoutSec 20
  $in = [System.IO.File]::OpenRead($tmp)
  try {
    $gz = New-Object System.IO.Compression.GzipStream($in, [System.IO.Compression.CompressionMode]::Decompress)
    $sr = New-Object System.IO.StreamReader($gz)
    try { $text = $sr.ReadToEnd() } finally { $sr.Dispose(); $gz.Dispose() }
  } finally { $in.Dispose(); Remove-Item $tmp -Force -ErrorAction SilentlyContinue }
  return $text | ConvertFrom-Json
}

$rows = New-Object System.Collections.Generic.List[object]
$failed = New-Object System.Collections.Generic.List[string]
$index = 0

foreach ($p in $products) {
  $index++
  $id = [string]$p.outputId
  $isParticleResource = ($p.outputType -ne "物品") -and ($furnaceProductIds -contains [string]$p.id)
  $detail = $null
  if (-not $isParticleResource) {
    try { $detail = Get-ItemDetail $id } catch { $failed.Add("$($p.name) ($id)") }
  }
  Write-Progress -Activity "抓取物品详情" -Status "$index / $($products.Count)  $($p.name)" -PercentComplete ($index * 100 / $products.Count)

  $facilities = @()
  $tech = @()
  $category = ""
  $tier = ""
  $sellPrice = $null
  $currency = ""
  $recipeMaterials = @()
  $recipeQty = 1
  $recipeSource = ""

  if ($detail) {
    foreach ($rel in @($detail.relations)) {
      if (-not $rel) { continue }
      $target = [string]$rel.target
      if ($rel.relation -eq "获取方式") {
        $fac = if ($target.StartsWith("家园-")) { $target.Substring(3) } else { $target }
        if ($fac -ne "闪亮奇珍") { $facilities += $fac }
      } elseif ($rel.relation -eq "所需家园科技") {
        $tech += $target
      }
    }
    $fields = @($detail.itemProperties.fields)
    $catField = $fields | Where-Object { $_.key -eq "type" } | Select-Object -First 1
    if ($catField) { $category = [string]$catField.value }
    # wiki 物品详情的 type 字段会把任务道具标错成“木材”，以标签“任务”为准。
    if (@($detail.tags) -contains "任务") { $category = "任务道具" }
    if ($detail.subtitle) { $tier = [string]$detail.subtitle }
    if ($detail.exchangeUsage -and $detail.exchangeUsage.sellEntry) {
      $sellPrice = $detail.exchangeUsage.sellEntry.price
      $currency = [string]$detail.exchangeUsage.sellEntry.currencyName
    }
    $recipe = @($detail.productRecipes) | Select-Object -First 1
    if ($recipe) {
      foreach ($need in @($recipe.required)) {
        $recipeMaterials += [pscustomobject]@{ name = [string]$need.name; quantity = [double]$need.quantity }
      }
      if ($recipe.quantity) { $recipeQty = [double]$recipe.quantity }
      $recipeSource = "wiki-detail"
    }
  }

  # 详情没给配方时退回汇总文件里的材料
  if ($recipeMaterials.Count -eq 0 -and $p.materials -and $p.materials.Count -gt 0) {
    foreach ($mat in $p.materials) {
      $recipeMaterials += [pscustomobject]@{ name = [string]$mat.name; quantity = [double]$mat.quantity }
    }
    $recipeSource = "homestead-summary"
  }

  $img = [string]$p.image
  if ($furnaceProductIds -contains [string]$p.id) {
    $facilities = @("元素石炉")
  }
  if ($facilityOverrides.ContainsKey([string]$p.id)) {
    $facilities = @($facilityOverrides[[string]$p.id])
  }
  if ($isParticleResource) {
    if ($particleMeta.ContainsKey([string]$p.id)) {
      $id = [string]$particleMeta[[string]$p.id].outputId
      $img = [string]$particleMeta[[string]$p.id].image
    }
    if (-not $tier) { $tier = "1星" }
    if (-not $category) { $category = "元素微粒" }
    if (-not $recipeSource) { $recipeSource = "game-lua" }
  }
  $tab = ""
  $materialOptions = @()
  if ($particleOptions.ContainsKey([string]$p.id)) {
    foreach ($part in $particleOptions[[string]$p.id].Split(",")) {
      $kv = $part.Split("x")
      $materialOptions += [pscustomobject]@{ name = [string]$particleNames[$kv[0]]; quantity = [double]$kv[1] }
    }
  }
  if ($existingById.ContainsKey([string]$p.id) -and $existingById[[string]$p.id].tab) {
    $tab = [string]$existingById[[string]$p.id].tab
  }

  $rows.Add([pscustomobject]@{
    id        = [string]$p.id
    name      = [string]$p.name
    outputId  = $id
    tier      = $tier
    category  = $category
    facilities = @($facilities | Select-Object -Unique)
    tech      = @($tech | Select-Object -Unique)
    duration  = [double]$p.duration
    outputQty = [double]$p.outputQty
    materials = @($recipeMaterials)
    materialOptions = @($materialOptions)
    materialsFrom = $recipeSource
    sellPrice = $sellPrice
    currency  = $currency
    image     = $img
    tab       = $tab
  })
}

Write-Progress -Activity "抓取物品详情" -Completed

$missing = New-Object System.Collections.Generic.List[string]
foreach ($row in $rows) {
  if (@($row.materials).Count -eq 0 -and $row.materialsFrom -ne "game-lua") {
    $missing.Add([string]$row.name)
  }
}

$itemsArr = $rows.ToArray()
$missingArr = $missing.ToArray()
$failedArr = $failed.ToArray()

$payload = [ordered]@{
  source           = "https://promilia.wiki/content/v2/details/items/<id>.json.gz"
  dataVersion      = [string]$src.version
  fetchedAt        = (Get-Date).ToString("yyyy-MM-dd")
  count            = [int]$rows.Count
  missingMaterials = $missingArr
  failed           = $failedArr
  items            = $itemsArr
}

$json = $payload | ConvertTo-Json -Depth 8
Set-Content -Path $outPath -Value $json -Encoding utf8

Write-Host "写出 $outPath"
$withMat = 0; foreach ($r in $rows) { if (@($r.materials).Count -gt 0) { $withMat++ } }; Write-Host ("配方齐的：" + $withMat + " / " + $rows.Count)
Write-Host ("仍缺材料的：" + $payload.missingMaterials.Count)
Write-Host ("请求失败：" + $failed.Count)
