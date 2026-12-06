# Deploy the Ariadne realm to a gno.land chain (Onyx by default).
# PowerShell mirror of scripts/deploy.sh. See that file for notes on
# behavior; this script never reads or stores a mnemonic or password.
#
# Usage:
#   scripts\deploy.ps1
#   $env:KEY='mykey'; scripts\deploy.ps1

$ErrorActionPreference = 'Stop'
$env:PATH = "C:\Program Files\Go\bin;$env:USERPROFILE\go\bin;$env:PATH"

$Key      = if ($env:KEY)      { $env:KEY }      else { 'ariadne-dev' }
$Remote   = if ($env:REMOTE)   { $env:REMOTE }   else { 'https://rpc.onyx.testnets.gno.land:443' }
$ChainID  = if ($env:CHAIN_ID) { $env:CHAIN_ID } else { 'onyx-1' }
$RealmSub = if ($env:REALM_SUB) { $env:REALM_SUB } else { 'ariadne' }
$GasFee   = if ($env:GAS_FEE)  { $env:GAS_FEE }  else { '1000000ugnot' }
$GasWant  = if ($env:GAS_WANT) { $env:GAS_WANT } else { '50000000' }

if (-not (Get-Command gnokey -ErrorAction SilentlyContinue)) {
    Write-Error "gnokey not on PATH"
}

$list = @(gnokey list)
$addr = $null
for ($i = 0; $i -lt $list.Count; $i++) {
    $line = [string]$list[$i]
    if ($line -match [regex]::Escape($Key)) {
        for ($j = $i; $j -lt [math]::Min($i + 3, $list.Count); $j++) {
            $scan = [string]$list[$j]
            if ($scan -match '(g1[a-z0-9]{30,})') {
                $addr = $Matches[1]
                break
            }
        }
        if ($addr) { break }
    }
}
if (-not $addr) {
    Write-Error "Could not read address for key '$Key'. Create it first: gnokey add $Key"
}

$realmPath = "gno.land/r/$addr/$RealmSub"
Write-Host "key:    $Key ($addr)"
Write-Host "remote: $Remote"
Write-Host "chain:  $ChainID"
Write-Host "realm:  $realmPath"

$pkgDir = Join-Path $PSScriptRoot '..\realm\ariadne' | Resolve-Path
$workDir = Join-Path ([IO.Path]::GetTempPath()) ("ariadne-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force $workDir | Out-Null
Copy-Item "$pkgDir\*" $workDir -Recurse
Set-Content -Encoding utf8 -Path (Join-Path $workDir 'gnomod.toml') -Value @"
module = "$realmPath"
gno = "0.9"
"@

try {
    $gnokeyArgs = @(
        'maketx', 'addpkg',
        '-pkgpath', $realmPath,
        '-pkgdir', $workDir,
        '-gas-fee', $GasFee,
        '-gas-wanted', $GasWant,
        '-chainid', $ChainID,
        '-remote', $Remote,
        '-broadcast',
        '-send', '',
        $Key
    )
    & gnokey @gnokeyArgs
    if ($LASTEXITCODE -ne 0) { throw "gnokey addpkg failed" }
} finally {
    Remove-Item -Recurse -Force $workDir -ErrorAction SilentlyContinue
}

Write-Host ""
Write-Host "Realm deployed. Next, set the indexer address:"
Write-Host "  gnokey maketx call ``"
Write-Host "    -pkgpath `"$realmPath`" ``"
Write-Host "    -func SetIndexer -args `"<indexer-address>`" ``"
Write-Host "    -gas-fee $GasFee -gas-wanted 5000000 ``"
Write-Host "    -chainid `"$ChainID`" -remote `"$Remote`" -broadcast -send `"`" $Key"
