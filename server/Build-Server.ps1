param([string]$Go = 'go', [switch]$UpdatePVFDefault, [switch]$SkipEnvEnsure, [switch]$WarmCache, [switch]$SkipCacheWarm)
$ErrorActionPreference = 'Stop'

# 编译环境自举（业主 2026-10-05 指示：编译时自动触发，如果不存在整包就触发）。
#
# 背景：依赖缓存包 tools/tools-gopath-mod.zip 约 62.7 MB，单次推送会被远端断开
# （send-pack: unexpected disconnect），所以仓库里只存分片 tools/tools-gopath-mod.zip.partNN。
# 这里在编译前检查：整包不在、但分片在 → 先调 scripts/assemble-gopath-mod.ps1 拼回，
# 该脚本会按 tools/manifest.json 的 size/sha256 校验，幂等（已就绪则零写入）。
#
# -SkipEnvEnsure 只给测试/排查用：跳过这段，直接编译。
$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$PackPath = Join-Path $RepoRoot 'tools\tools-gopath-mod.zip'
$PartGlob = 'tools-gopath-mod.zip.part*'

if (-not $SkipEnvEnsure -and -not (Test-Path -LiteralPath $PackPath)) {
    $parts = @(Get-ChildItem -LiteralPath (Join-Path $RepoRoot 'tools') -File -Filter $PartGlob -ErrorAction SilentlyContinue)
    if ($parts.Count -gt 0) {
        Write-Output ("依赖缓存整包不存在，发现 {0} 个分片：先拼装…" -f $parts.Count)
        & (Join-Path $RepoRoot 'scripts\assemble-gopath-mod.ps1') -RepoRoot $RepoRoot
        if ($LASTEXITCODE -ne 0) { throw ("拼装 tools-gopath-mod.zip 失败（exit {0}）" -f $LASTEXITCODE) }
    } else {
        Write-Output '依赖缓存整包与分片都不在：跳过拼装（若编译失败，请按 tools/manifest.json 取 gopath-mod 包）。'
    }
}

Push-Location (Join-Path $PSScriptRoot 'work/dfo-lan')
try {
    # 正式构建仅使用现役生成源码并编译，不附带测试或 vet。
    $parserPackages = @(& $Go list -trimpath -deps -export -f '{{.ImportPath}} {{.BuildID}}' ./internal/gamedata)
    if ($LASTEXITCODE -ne 0 -or $parserPackages.Count -eq 0) { throw 'PVF parser identity unavailable' }
    $parserBytes = [System.Text.Encoding]::UTF8.GetBytes(($parserPackages | Sort-Object -CaseSensitive) -join "`n")
    $parserHasher = [System.Security.Cryptography.SHA256]::Create()
    try {
        $parserIdentity = [System.BitConverter]::ToString($parserHasher.ComputeHash($parserBytes)).Replace('-', '').ToLowerInvariant()
    } finally {
        $parserHasher.Dispose()
    }
    & $Go build -trimpath -ldflags "-X dfolan/internal/gamedata.releaseParserIdentity=$parserIdentity" -o bin/wireprobe-handoff-source.exe ./cmd/wireprobe
    if ($LASTEXITCODE -ne 0) { throw 'Build failed' }
    & $Go build -trimpath -o bin/dfolauncher.exe ./cmd/dfolauncher
    if ($LASTEXITCODE -ne 0) { throw 'Native launcher build failed' }
    & $Go build -trimpath -o bin/dfo-tool.exe ./cmd/dfo-tool
    if ($LASTEXITCODE -ne 0) { throw 'Storage and maintenance tool build failed' }
    if ($UpdatePVFDefault -or -not (Test-Path -LiteralPath bin/wireprobe-pvf.exe)) {
        Copy-Item -LiteralPath bin/wireprobe-handoff-source.exe -Destination bin/wireprobe-pvf.exe -Force
        Write-Output 'Built source and default PVF gateway; archived39 was preserved.'
    } else {
        Write-Output 'Built source candidate; confirmed PVF gateway was preserved. Use -UpdatePVFDefault to publish an accepted build.'
    }
} finally { Pop-Location }

# 派生缓存预热（2026-10-17）：网关的派生缓存按「服务端二进制身份 × 数据指纹」落键，
# 每次重建网关都会让缓存整体失效——用户下一次「开始游戏」要现场重建，实测 8~12 分钟。
# 用户显式请求 -WarmCache 时再烘热；默认正式构建完成后直接结束。
#
# 预热与构建同一条命令链，失败不改变构建结论（产物已经就位），只提示下次启动会现场重建。
if ($WarmCache -and -not $SkipCacheWarm) {
    $WarmLauncher = Join-Path $PSScriptRoot 'work/dfo-lan/bin/dfolauncher.exe'
    $WarmConfig = Join-Path $RepoRoot 'launcher.local.json'
    if ((Test-Path -LiteralPath $WarmLauncher) -and (Test-Path -LiteralPath $WarmConfig)) {
        Write-Output '派生缓存预热：跑一遍网关准备（不监听、不写 ready.json），让下一次「开始游戏」命中热缓存…'
        Push-Location $RepoRoot
        try {
            & $WarmLauncher launch --prepare-only
            if ($LASTEXITCODE -ne 0) {
                Write-Output ("派生缓存预热失败（exit {0}）：构建产物不受影响，但下一次启动会在游戏里现场重建派生缓存。" -f $LASTEXITCODE)
            } else {
                Write-Output '派生缓存预热完成。'
            }
        } catch {
            Write-Output ("派生缓存预热异常：{0}（构建产物不受影响）" -f $_.Exception.Message)
        } finally { Pop-Location }
    } else {
        Write-Output '派生缓存预热跳过：缺少 dfolauncher.exe 或 launcher.local.json（仅开发机/解包目录会出现）。'
    }
}
