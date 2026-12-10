# Run from PowerShell with Docker Desktop in Linux container mode.
$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '..')
try {
    if (!(Test-Path -LiteralPath '.env')) { Copy-Item .env.example .env }
    $path = (Resolve-Path .env).Path
    $config = [IO.File]::ReadAllText($path)
    $poolSetting = '(?m)^[ \t]*(?:export[ \t]+)?DB_POOL_MAX[ \t]*='
    if ($config -cnotmatch $poolSetting) {
        $config += [Environment]::NewLine + 'DB_POOL_MAX=8'
    } else {
        $config = [regex]::Replace($config, "($poolSetting)[ \t]*(?=\r?$)", '${1}8')
    }
    $legacy = if (Test-Path -LiteralPath '.env.hw3') { [IO.File]::ReadAllText((Resolve-Path .env.hw3).Path) } else { '' }
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try {
        foreach ($key in 'HW3_DB_PASSWORD','HW3_AUTH_PASSWORD','HW3_ADS_PASSWORD','HW3_CONF_PASSWORD','HW3_OPERATOR_PASSWORD','HW3_CSRF_SECRET') {
            $pattern = "(?m)^${key}=([^\r\n]*)"
            $entry = [regex]::Match($config, $pattern)
            $old = [regex]::Match($legacy, $pattern)
            if ($entry.Success -and $entry.Groups[1].Value.Trim()) {
                continue
            } elseif ($old.Success -and $old.Groups[1].Value.Trim()) {
                $value = $old.Groups[1].Value
            } else {
                $bytes = New-Object byte[] 32
                $rng.GetBytes($bytes)
                $value = [BitConverter]::ToString($bytes).Replace('-', '')
            }
            if ($entry.Success) {
                $config = $config.Remove($entry.Index, $entry.Length).Insert($entry.Index, "$key=$value")
            } else {
                $config += [Environment]::NewLine + "$key=$value"
            }
        }
        if ($config -cne [IO.File]::ReadAllText($path)) { [IO.File]::WriteAllText($path, $config) }
    } finally { $rng.Dispose() }
    docker compose up --build -d
    if ($LASTEXITCODE) { throw "Compose exited with code $LASTEXITCODE" }
    for ($i = 0; $i -lt 45; $i++) {
        try {
            $null = Invoke-RestMethod 'http://127.0.0.1:18080/api/categories' -TimeoutSec 2
            $null = Invoke-RestMethod 'http://127.0.0.1:18080/api/search?q=Xiaomi' -TimeoutSec 4
            $targets = (Invoke-RestMethod 'http://127.0.0.1:9090/api/v1/targets' -TimeoutSec 2).data.activeTargets
            if (@($targets | Where-Object { $_.health -eq 'up' }).Count -ne 5) {
                Start-Sleep -Seconds 1
                continue
            }
            Write-Output 'GoGet API ready at http://127.0.0.1:18080/api/categories'
            Write-Output 'Prometheus targets at http://127.0.0.1:9090/targets'
            return
        } catch { Start-Sleep -Seconds 1 }
    }
    throw 'Catalog, search or monitoring did not become ready. Check docker compose logs'
} finally { Pop-Location }
