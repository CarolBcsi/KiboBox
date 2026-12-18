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
$outPath = Join-Path $root "assets\data\crafting.json"

$src = Get-Content $srcPath -Raw | ConvertFrom-Json
$products = $src.products | Where-Object { $_.outputType -eq "物品" }
Write-Host "物品类产物：$($products.Count) 条"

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

foreach ($p in $products) {
  $index++
  $id = [string]$p.outputId
  $detail = $null
  try { $detail = Get-ItemDetail $id } catch { $failed.Add("$($p.name) ($id)") }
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

  if ($furnaceProductIds -contains [string]$p.id) {
    $facilities = @("元素石炉")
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
    materialsFrom = $recipeSource
    sellPrice = $sellPrice
    currency  = $currency
    image     = [string]$p.image
  })
}

Write-Progress -Activity "抓取物品详情" -Completed

$missing = New-Object System.Collections.Generic.List[string]
foreach ($row in $rows) { if (@($row.materials).Count -eq 0) { $missing.Add([string]$row.name) } }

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
