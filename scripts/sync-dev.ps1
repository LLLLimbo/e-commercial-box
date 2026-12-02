param(
    [string]$Run = "",
    [switch]$SkipSync,
    [switch]$IncludeEnvLocal
)

$ErrorActionPreference = "Stop"

$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$CredFile = Join-Path $RepoRoot ".dev-server.local"

if (-not (Test-Path $CredFile)) {
    throw "Missing .dev-server.local at repository root."
}

$cfg = @{}
foreach ($line in Get-Content $CredFile) {
    $trimmed = $line.Trim()
    if (-not $trimmed -or $trimmed.StartsWith("#")) { continue }
    $idx = $trimmed.IndexOf("=")
    if ($idx -gt 0) {
        $k = $trimmed.Substring(0, $idx).Trim()
        $v = $trimmed.Substring($idx + 1).Trim()
        $cfg[$k] = $v
    }
}

$RemoteHost = $cfg["HOST"]
$RemoteUser = $cfg["USER"]
$RemotePass = $cfg["PASSWORD"]
$RemoteWorkspace = $cfg["WORKSPACE"]

if (-not $RemoteHost -or -not $RemoteUser -or -not $RemoteWorkspace) {
    throw ".dev-server.local must define HOST, USER, and WORKSPACE."
}

$Target = "$RemoteUser@$RemoteHost"

$AskpassCmd = $null
$AskpassPs1 = $null
$HadAskpass = Test-Path Env:SSH_ASKPASS
$PrevAskpass = $env:SSH_ASKPASS
$HadAskpassReq = Test-Path Env:SSH_ASKPASS_REQUIRE
$PrevAskpassReq = $env:SSH_ASKPASS_REQUIRE
$HadDisplay = Test-Path Env:DISPLAY
$PrevDisplay = $env:DISPLAY

function Enable-Askpass {
    if ($RemotePass) {
        $id = [guid]::NewGuid().ToString("N")
        $script:AskpassPs1 = Join-Path $env:TEMP ("ecb_ap_$id.ps1")
        $script:AskpassCmd = Join-Path $env:TEMP ("ecb_ap_$id.cmd")
        @'
param($p)
$l = Get-Content $p | Where-Object { $_ -match '^PASSWORD=' } | Select-Object -First 1
if ($l) { Write-Output ($l -replace '^PASSWORD=', '') }
'@ | Set-Content -Path $script:AskpassPs1 -Encoding UTF8
        "@echo off`r`npowershell -NoProfile -ExecutionPolicy Bypass -File `"$($script:AskpassPs1)`" `"$CredFile`"" | Set-Content -Path $script:AskpassCmd -Encoding ASCII
        $env:SSH_ASKPASS = $script:AskpassCmd
        $env:SSH_ASKPASS_REQUIRE = "force"
        if (-not $env:DISPLAY) { $env:DISPLAY = "dummy:0" }
    }
}

function Disable-Askpass {
    if ($script:AskpassCmd) { Remove-Item $script:AskpassCmd -Force -ErrorAction SilentlyContinue }
    if ($script:AskpassPs1) { Remove-Item $script:AskpassPs1 -Force -ErrorAction SilentlyContinue }
    if ($HadAskpass) { $env:SSH_ASKPASS = $PrevAskpass } else { Remove-Item Env:SSH_ASKPASS -ErrorAction SilentlyContinue }
    if ($HadAskpassReq) { $env:SSH_ASKPASS_REQUIRE = $PrevAskpassReq } else { Remove-Item Env:SSH_ASKPASS_REQUIRE -ErrorAction SilentlyContinue }
    if ($HadDisplay) { $env:DISPLAY = $PrevDisplay } else { Remove-Item Env:DISPLAY -ErrorAction SilentlyContinue }
}

$SshOpts = @("-o", "StrictHostKeyChecking=accept-new", "-o", "ConnectTimeout=15")

Enable-Askpass
try {
    if (-not $SkipSync) {
        $TarTemp = Join-Path $env:TEMP ("ecb_sync_" + [guid]::NewGuid().ToString("N") + ".tar.gz")
        $Excludes = @(
            "--exclude=.git",
            "--exclude=.openidea",
            "--exclude=node_modules",
            "--exclude=*/node_modules",
            "--exclude=target",
            "--exclude=*/target",
            "--exclude=dist",
            "--exclude=*/dist",
            "--exclude=build",
            "--exclude=coverage",
            "--exclude=.dev-server.local",
            "--exclude=*.log",
            "--exclude=server/backend/bin",
            "--exclude=server/admin/.umi",
            "--exclude=server/admin/.umi-production"
        )
        if (-not $IncludeEnvLocal) {
            $Excludes += "--exclude=.env.local"
            $Excludes += "--exclude=.env.*.local"
        }

        Write-Host "Packing workspace for $Target..."
        Push-Location $RepoRoot
        try {
            & tar @Excludes -czf $TarTemp .
            if ($LASTEXITCODE -ne 0) { throw "tar failed with exit code $LASTEXITCODE" }
        } finally {
            Pop-Location
        }

        $RemoteTar = "/tmp/ecb_sync_$([guid]::NewGuid().ToString('N')).tar.gz"
        Write-Host "Uploading archive to ${RemoteHost}:$RemoteWorkspace..."
        & scp @SshOpts $TarTemp "${Target}:$RemoteTar"
        if ($LASTEXITCODE -ne 0) {
            Remove-Item $TarTemp -Force -ErrorAction SilentlyContinue
            throw "scp failed with exit code $LASTEXITCODE"
        }
        Remove-Item $TarTemp -Force -ErrorAction SilentlyContinue

        $ExtractCmd = "mkdir -p '$RemoteWorkspace' && tar -xzf '$RemoteTar' -C '$RemoteWorkspace' && rm -f '$RemoteTar'"
        & ssh @SshOpts $Target $ExtractCmd
        if ($LASTEXITCODE -ne 0) { throw "Remote extract failed with exit code $LASTEXITCODE" }
        Write-Host "Sync complete."
    }

    if ($Run) {
        $FullScript = ("export PATH=""`$HOME/.local/bin:`$HOME/go/bin:`$HOME/.cargo/bin:`$PATH""`ncd ""$RemoteWorkspace""`n$Run") -replace "`r`n", "`n"
        $B64 = [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($FullScript))
        $Wrapped = "bash -lc 'echo $B64 | base64 -d | bash -e'"
        & ssh @SshOpts $Target $Wrapped
        exit $LASTEXITCODE
    }
} finally {
    Disable-Askpass
}
