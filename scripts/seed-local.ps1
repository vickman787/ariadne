# Seed a locally running gnodev with Ariadne fixture data.
#
# Prereqs (run these yourself before this script):
#   1. In one terminal, from %USERPROFILE%\src\gno\examples\gno.land\r\ariadne\
#      (populated by scripts/test-realm.ps1):
#          gnodev
#      gnodev loads every realm under examples/ including the Ariadne
#      copy. It prints a mnemonic and funds a default key named "test1".
#   2. Import that key into your own gnokey home:
#          gnokey add -recover test1   # paste the mnemonic gnodev printed
#      gnodev's default dev mnemonic is deterministic and documented in
#      the gno repo; it is NEVER a production key.
#   3. Once gnokey knows test1, run:
#          scripts\seed-local.ps1
#
# The script sets test1 as indexer, then pushes a small graph that
# exercises every Render route (new versions, outdated chain, stdlib
# import, family listing).

$ErrorActionPreference = 'Stop'
$env:PATH = "C:\Program Files\Go\bin;$env:USERPROFILE\go\bin;$env:PATH"

$realm   = 'gno.land/r/ariadne'
$chainID = 'dev'
$remote  = 'http://127.0.0.1:26657'
$key     = 'test1'
$gasFee  = '1000000ugnot'
$gasWant = '20000000'

function Call($func, $args) {
    $cmdArgs = @(
        'maketx', 'call',
        '-pkgpath', $realm,
        '-func', $func,
        '-gas-fee', $gasFee,
        '-gas-wanted', $gasWant,
        '-chainid', $chainID,
        '-remote', $remote,
        '-broadcast',
        '-send', ''
    )
    foreach ($a in $args) { $cmdArgs += @('-args', $a) }
    $cmdArgs += @($key)
    & gnokey @cmdArgs
    if ($LASTEXITCODE -ne 0) {
        throw "gnokey call $func failed"
    }
}

# Indexer address = test1's own address. `gnokey list` prints it.
$test1Addr = (gnokey list | Select-String -Pattern 'test1' -Context 0,1 | ForEach-Object { $_.Context.PostContext[0] }).Trim()
if (-not $test1Addr -or $test1Addr -notmatch '^g1') {
    throw "Could not read test1 address from gnokey list"
}
Write-Host "Indexer will be: $test1Addr"

Call 'SetIndexer' @($test1Addr)
Call 'SetSyncedBlock' @('7')

# Graph that touches every route (matches render_sample_test):
#   avl v0 / v1 (imports seqid/v0) / v2
#   seqid v0 / v1
#   ufmt v0
#   r/me/app/v1 (imports avl/v1, ufmt/v0, chain)
Call 'Upsert' @('gno.land/p/nt/avl/v0',    'package', '',                          $test1Addr, '1')
Call 'Upsert' @('gno.land/p/nt/avl/v1',    'package', 'gno.land/p/nt/seqid/v0',    $test1Addr, '2')
Call 'Upsert' @('gno.land/p/nt/avl/v2',    'package', '',                          $test1Addr, '3')
Call 'Upsert' @('gno.land/p/nt/ufmt/v0',   'package', '',                          $test1Addr, '4')
Call 'Upsert' @('gno.land/p/nt/seqid/v0',  'package', '',                          $test1Addr, '5')
Call 'Upsert' @('gno.land/p/nt/seqid/v1',  'package', '',                          $test1Addr, '6')
Call 'Upsert' @('gno.land/r/me/app/v1',    'realm',   'gno.land/p/nt/avl/v1,gno.land/p/nt/ufmt/v0,chain', $test1Addr, '7')

Write-Host ""
Write-Host "Seed complete. Open the Render routes in your browser:"
Write-Host "  $remote replaced by gnoweb port (default 8888):"
Write-Host "  http://127.0.0.1:8888/r/ariadne:"
Write-Host "  http://127.0.0.1:8888/r/ariadne:pkg/gno.land/r/me/app/v1"
Write-Host "  http://127.0.0.1:8888/r/ariadne:check/gno.land/r/me/app/v1"
Write-Host "  http://127.0.0.1:8888/r/ariadne:family/gno.land/p/nt/avl"
