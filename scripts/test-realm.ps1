# Mirrors realm/ariadne/ into the local gno examples tree and runs
# `gno test` from there.
#
# Why the copy: `gno test` run in-place in this repo tries to fetch
# dependencies (gno.land/p/nt/avl/v0 etc.) via RPC, which currently
# mishandles Windows path separators and fails. Testing from inside
# the gno source tree resolves them locally. The repo is still the
# source of truth; the copy is overwritten every run.

$ErrorActionPreference = 'Stop'
$repoRealm = Join-Path $PSScriptRoot '..\realm\ariadne' | Resolve-Path
$gnoRoot   = Join-Path $env:USERPROFILE 'src\gno'
$examples  = Join-Path $gnoRoot 'examples\gno.land\r\ariadne'

if (-not (Test-Path $gnoRoot)) {
    Write-Error "gno source tree not found at $gnoRoot. See docs/DECISIONS.md."
}

if (Test-Path $examples) { Remove-Item -Recurse -Force $examples }
New-Item -ItemType Directory -Force $examples | Out-Null
Copy-Item "$repoRealm\*" $examples -Recurse

$env:PATH = "C:\Program Files\Go\bin;$env:USERPROFILE\go\bin;$env:PATH"
Set-Location $examples
gno test @Args .
