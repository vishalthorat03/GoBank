$ErrorActionPreference = "Stop"
$project = "gobank" + [guid]::NewGuid().ToString("N")
function New-DemoSecret { [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32)) }
$old = $env:TOKEN_ONE,$env:TOKEN_TWO,$env:DB_PASSWORD
try {
    $env:TOKEN_ONE = New-DemoSecret
    $env:TOKEN_TWO = New-DemoSecret
    $env:DB_PASSWORD = New-DemoSecret
    docker compose -p $project up -d --build api
    if ($LASTEXITCODE) { throw "Stack failed" }
    $url = "http://" + (docker compose -p $project port api 8090)
    $headers = @{ Authorization = "Bearer $env:TOKEN_ONE"; 'Idempotency-Key' = [guid]::NewGuid().ToString() }
    foreach ($expected in $false,$true) {
        $response = Invoke-RestMethod "$url/transfers" -Method Post -Headers $headers -Body '{"to":2,"amount":500}' -ContentType application/json
        if ($response.replayed -ne $expected) { throw 'Replay mismatch' }
        $response | ConvertTo-Json -Compress
    }
    $balance = Invoke-RestMethod "$url/balance" -Headers $headers
    if ($balance.balance -ne 99500) { throw 'Balance mismatch' }
    $balance | ConvertTo-Json -Compress
    docker compose -p $project run --build --rm check
    if ($LASTEXITCODE) { throw "Checks failed" }
} finally {
    docker compose -p $project --profile test down -v
    $env:TOKEN_ONE,$env:TOKEN_TWO,$env:DB_PASSWORD = $old
}
