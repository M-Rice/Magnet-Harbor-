param([string]$PnpmScript = $env:MP_PNPM_CJS)
$ErrorActionPreference = 'Stop'
$projectRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
function Invoke-Pnpm([string[]]$Arguments) {
    if ($PnpmScript) { & node $PnpmScript @Arguments } else { & pnpm @Arguments }
    if ($LASTEXITCODE -ne 0) { throw 'pnpm command failed' }
}
Push-Location (Join-Path $projectRoot 'web')
try {
    Invoke-Pnpm -Arguments @('install', '--frozen-lockfile')
    Invoke-Pnpm -Arguments @('build')
} finally { Pop-Location }
& node (Join-Path $projectRoot 'scripts/embed.mjs')
if ($LASTEXITCODE -ne 0) { throw 'Embedding web assets failed' }
$outputDir = Join-Path $projectRoot 'dist'
New-Item -ItemType Directory -Path $outputDir -Force | Out-Null
Push-Location (Join-Path $projectRoot 'server')
$previousCgo = $env:CGO_ENABLED
try {
    $env:CGO_ENABLED = '0'
    & go build -trimpath -ldflags '-s -w' -o (Join-Path $outputDir 'magnet-player.exe') './cmd/server'
    if ($LASTEXITCODE -ne 0) { throw 'Go build failed' }
} finally { $env:CGO_ENABLED = $previousCgo; Pop-Location }
Copy-Item -LiteralPath (Join-Path $projectRoot 'server/config.example.yaml') -Destination (Join-Path $outputDir 'config.example.yaml') -Force
& node (Join-Path $projectRoot 'scripts/licenses.mjs')
if ($LASTEXITCODE -ne 0) { throw 'License collection failed' }
foreach ($doc in 'LICENSE','THIRD_PARTY_NOTICES.md','README.md') {
    Copy-Item -LiteralPath (Join-Path $projectRoot $doc) -Destination $outputDir -Force
}
Write-Host 'Built dist/magnet-player.exe. Configure authentication before starting.'
