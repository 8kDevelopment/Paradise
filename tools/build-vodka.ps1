# Builds VODKA from source for Paradise. GPL-3.0. Runs on Windows PowerShell 5.1.
param([Parameter(Mandatory)][string]$Repo, [Parameter(Mandatory)][string]$Work, [Parameter(Mandatory)][string]$Out, [switch]$Rdna)
$ErrorActionPreference = 'Stop'
function Step($t) { Write-Host ''; Write-Host "== $t" -ForegroundColor Cyan }
function Need($code, $t) { if ($code -ne 0) { throw "$t (code $code)" } }
function Update-Path {
    $env:Path = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' + [Environment]::GetEnvironmentVariable('Path', 'User') + ";$env:USERPROFILE\.cargo\bin;$env:ProgramFiles\Git\cmd"
}
function Has($n) { [bool](Get-Command $n -CommandType Application -ErrorAction SilentlyContinue) }
function Install($id, $name, $extra) {
    if (-not (Has 'winget.exe')) { throw "Install $name first. Windows' own installer (winget) was not found." }
    Write-Host "Installing $name. Windows may ask for permission."
    $a = @('install', '--id', $id, '--exact', '--accept-source-agreements', '--accept-package-agreements') + $extra
    & winget.exe @a
    Update-Path
}
function Get-VC {
    $w = "${env:ProgramFiles(x86)}\Microsoft Visual Studio\Installer\vswhere.exe"
    if (Test-Path $w) { & $w -latest -products * -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath }
}
function Find-Dxc {
    $probe = Join-Path $env:TEMP 'paradise-probe.hlsl'
    Set-Content -LiteralPath $probe -Value '[numthreads(1,1,1)] void main() { }' -Encoding Ascii
    $bins = @(Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\dxc.exe" -ErrorAction SilentlyContinue | Sort-Object { [version]$_.Directory.Parent.Name } -Descending | ForEach-Object { $_.FullName })
    foreach ($d in $bins) {
        $p = Start-Process -FilePath $d -ArgumentList @('-nologo', '-T', 'cs_6_0', '-E', 'main', '-HV', '2021', "`"$probe`"", '-Fo', "`"$probe.dxil`"") -Wait -PassThru -NoNewWindow -RedirectStandardError "$probe.err"
        if ($p.ExitCode -eq 0) { return $d }
    }
}
try {
    Write-Host 'This installs any missing build tools (several GB), then compiles VODKA.'
    Write-Host 'On four cores it can take an hour or more. You can close this window to stop.'
    Step 'Tools'
    Update-Path
    if (-not (Has 'git.exe')) { Install 'Git.Git' 'Git' @() }
    if (-not (Has 'rustup.exe')) { Install 'Rustlang.Rustup' 'Rust' @() }
    if (-not (Get-VC)) { Install 'Microsoft.VisualStudio.2022.BuildTools' 'Visual Studio Build Tools' @('--override', '--wait --passive --norestart --add Microsoft.VisualStudio.Workload.VCTools --includeRecommended') }
    if (-not (Get-VC)) { throw 'The Visual Studio C++ tools are still missing. Restart the PC, then try again.' }
    foreach ($t in 'git.exe', 'cargo.exe') { if (-not (Has $t)) { throw "$t is still missing. Restart the PC, then try again." } }
    if (-not $env:DXC) {
        $env:DXC = Find-Dxc
        if (-not $env:DXC) { Install 'Microsoft.WindowsSDK.10.0.22621' 'Windows SDK' @(); $env:DXC = Find-Dxc }
        if (-not $env:DXC) { throw 'No shader compiler (dxc.exe) that supports HLSL 2021 was found.' }
    }

    Step 'Source'
    if (Test-Path -LiteralPath $Work) {
        # A clean copy each time. Only the compiled cache (target) is kept, to make rebuilds faster.
        $origin = & git.exe -C $Work config --get remote.origin.url
        if ($origin -ne $Repo) { throw "$Work holds something else. Move it away first." }
        & git.exe -C $Work fetch --depth 1 origin HEAD; Need $LASTEXITCODE 'Could not download the source'
        & git.exe -C $Work reset --hard FETCH_HEAD; Need $LASTEXITCODE 'Could not update the source'
    } else {
        & git.exe clone --depth 1 -- $Repo $Work; Need $LASTEXITCODE 'Could not download the source'
    }

    # HLSL reserves the name "matrix", which some replacement shaders use for a variable.
    $utf8 = New-Object Text.UTF8Encoding($false)
    foreach ($f in @(Get-ChildItem (Join-Path $Work 'shaders\replace\*.hlsl') -ErrorAction SilentlyContinue)) {
        $t = [IO.File]::ReadAllText($f.FullName)
        if ($t -cmatch 'ByteAddressBuffer\s+matrix\s*=') { [IO.File]::WriteAllText($f.FullName, ($t -creplace '\bmatrix\b', 'mtx'), $utf8) }
    }

    Step 'Compiling'
    if (-not $env:RUSTFLAGS) { $env:RUSTFLAGS = '-C target-cpu=x86-64-v3' }
    $env:CL = "$env:CL /source-charset:utf-8"
    Push-Location -LiteralPath $Work
    # Cargo writes its progress to the error stream, which must not stop this script.
    $ErrorActionPreference = 'Continue'
    & cargo.exe build --release --locked -p larp
    $code = $LASTEXITCODE
    $ErrorActionPreference = 'Stop'
    Pop-Location
    Need $code 'The build failed'

    Step 'Packing'
    if (Test-Path -LiteralPath $Out) { Remove-Item -LiteralPath $Out -Recurse -Force }
    New-Item -ItemType Directory -Path $Out | Out-Null
    Copy-Item -LiteralPath (Join-Path $Work 'target\release\vodka.exe') -Destination $Out
    Get-ChildItem (Join-Path $Work 'LICENSE*') | Copy-Item -Destination $Out
    if ($Rdna) {
        & (Join-Path $Work 'scripts\get-runtimes.ps1') -Destination $Out -Components Shaders
    } else {
        $pack = Join-Path $Work 'target\shader-replace'
        $dst = Join-Path $Out 'shader-replace'
        New-Item -ItemType Directory -Path (Join-Path $dst '.vodka-build') -Force | Out-Null
        $retired = @{}
        $list = Join-Path $Work 'crates\larp-gpu\src\retired_shaders.rs'
        if (Test-Path -LiteralPath $list) {
            foreach ($m in [regex]::Matches([IO.File]::ReadAllText($list), '"([0-9a-f]{16}\.(?:compute|pixel|vertex|mesh))"')) { $retired[$m.Groups[1].Value] = 1 }
        }
        $n = 0
        foreach ($f in Get-ChildItem -LiteralPath $pack -File) {
            if ($f.Name -notmatch '^([0-9a-f]{16}\.(compute|pixel|vertex|mesh))\.(dxil|views|interface|cbvs|srvs|tsrvs|tuavs)$') { continue }
            if ($retired.ContainsKey($Matches[1].ToLower())) { continue }
            Copy-Item -LiteralPath $f.FullName -Destination $dst; $n++
        }
        if ($n -eq 0) { throw 'The build made no replacement shaders.' }
        # The RTX 50 shadow shader.
        $rtx = Join-Path $pack 'nvidia-od\191ecaed66eea3b1.compute.dxil'
        if (Test-Path -LiteralPath $rtx) {
            New-Item -ItemType Directory -Path (Join-Path $dst 'nvidia-od') | Out-Null
            Copy-Item -LiteralPath $rtx -Destination (Join-Path $dst 'nvidia-od')
        }
    }
    if (-not (Test-Path -LiteralPath (Join-Path $Out 'shader-replace'))) { throw 'The replacement shaders are missing.' }
    Write-Host ''; Write-Host 'Done.' -ForegroundColor Green
    Start-Sleep -Seconds 2
    exit 0
} catch {
    Write-Host ''; Write-Host "Stopped: $($_.Exception.Message)" -ForegroundColor Red
    Read-Host 'Press Enter to close' | Out-Null
    exit 1
}
