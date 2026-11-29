# libmpv 取件的唯一实现，由 `make deps` 调用。
#
# 为什么不是一堆 recipe 行：make 的每一行是各自一个进程，$state 过不了行界。
# 于是「先看有没有 → 没有才下 → 验包 → 抽单文件 → 验 DLL」这条链只能写在一个
# 进程里，而 `make deps` 还要在已经就位时直接返回（不下 30MB）。哈希不写在
# 这里，由 Makefile 通过参数传进来——换版本时要改的地方仍然只有 Makefile 一处，
# 加上 third_party/mpv/README.md 那段说明。
#
# 失败一律抛异常，在最外层收成一个单行消息 + exit 1：PowerShell 自己的异常
# 格式是六行带 ANSI 的框，夹在 make 的输出里没人读得下去。make 的退出码是 2。
#
# 用法：
#   pwsh -NoProfile -File tools/deps/fetch-mpv.ps1 `
#     -Url <7z 地址> -ArchiveSha <包 sha256> -DllSha <DLL sha256> `
#     -Dll third_party/mpv/bin/libmpv-2.dll -Cache third_party/mpv/.cache

[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Url,
    [Parameter(Mandatory)][string]$ArchiveSha,
    [Parameter(Mandatory)][string]$DllSha,
    [Parameter(Mandatory)][string]$Dll,
    [Parameter(Mandatory)][string]$Cache
)

$ErrorActionPreference = 'Stop'

# 重定向时 pwsh 按控制台代码页（这台机器是 936）编码，管道里就成乱码；
# go 的工具写的是裸 UTF-8，这里跟着它们走。接在终端上时不碰——那时 pwsh
# 走的是控制台 API，中文本来就没事。
if ([Console]::IsOutputRedirected) {
    [Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
}

function Get-Sha256([string]$Path) {
    (Get-FileHash -Algorithm SHA256 -LiteralPath $Path).Hash.ToUpper()
}

function Get-Size([string]$Path) {
    '{0:N1} MB' -f ((Get-Item -LiteralPath $Path).Length / 1MB)
}

function Invoke-Fetch {
    $wantArchive = $ArchiveSha.ToUpper()
    $wantDll = $DllSha.ToUpper()

    # 1. 已经就位就到此为止：DLL 在、哈希对，什么都不下。
    if (Test-Path -LiteralPath $Dll -PathType Leaf) {
        $have = Get-Sha256 $Dll
        if ($have -eq $wantDll) {
            Write-Output "libmpv ok (already present): $Dll  $(Get-Size $Dll)"
            return
        }
        Write-Output "libmpv 哈希不符，重新取：got $have"
    }

    # 2. 缓存里的包能用就用，不能就下。
    $leaf = Split-Path -Leaf ([Uri]$Url).AbsolutePath
    if ([string]::IsNullOrWhiteSpace($leaf)) { $leaf = 'libmpv-dev.7z' }
    New-Item -ItemType Directory -Force -Path $Cache | Out-Null
    $archive = Join-Path $Cache $leaf

    $needDownload = $true
    if (Test-Path -LiteralPath $archive -PathType Leaf) {
        if ((Get-Sha256 $archive) -eq $wantArchive) {
            $needDownload = $false
            Write-Output "archive ok (cached): $archive  $(Get-Size $archive)"
        } else {
            Write-Output "archive 哈希不符，重新下载：$archive"
        }
    }

    if ($needDownload) {
        # curl.exe 在 %SystemRoot%\System32，Win10 起自带；HTTPS_PROXY 由它自己认。
        $curl = Join-Path $env:SystemRoot 'System32\curl.exe'
        if (-not (Test-Path -LiteralPath $curl)) { throw "curl.exe 不存在：$curl" }
        $partial = "$archive.part"
        Remove-Item -LiteralPath $partial -Force -ErrorAction SilentlyContinue
        Write-Output "downloading $Url"
        & $curl --fail --location --silent --show-error --retry 3 --output $partial $Url
        if ($LASTEXITCODE -ne 0) {
            Remove-Item -LiteralPath $partial -Force -ErrorAction SilentlyContinue
            throw "libmpv download failed: curl exit $LASTEXITCODE"
        }
        Move-Item -LiteralPath $partial -Destination $archive -Force
        $have = Get-Sha256 $archive
        if ($have -ne $wantArchive) { throw "archive sha256 mismatch: got '$($have.ToLower())'" }
        Write-Output "archive ok: $archive  $(Get-Size $archive)"
    }

    # 3. 只抽 libmpv-2.dll：include/ 里的头文件是手工维护的（render_d3d11.h 那条账
    #    写在 third_party/mpv/README.md），整包抽开会盖掉它。
    #    System32 的 tar.exe 是 bsdtar，能读 7z；PATH 上那个可能是 GNU tar，读不了。
    $bsdtar = Join-Path $env:SystemRoot 'System32\tar.exe'
    if (-not (Test-Path -LiteralPath $bsdtar)) { throw "tar.exe 不存在：$bsdtar" }

    $stage = Join-Path ([System.IO.Path]::GetTempPath()) ("alive-mpv-" + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Force -Path $stage | Out-Null
    try {
        & $bsdtar -xf $archive -C $stage libmpv-2.dll
        if ($LASTEXITCODE -ne 0) { throw "libmpv extract failed: tar exit $LASTEXITCODE" }

        $extracted = Join-Path $stage 'libmpv-2.dll'
        if (-not (Test-Path -LiteralPath $extracted -PathType Leaf)) {
            throw "libmpv extract failed: 包里没有 libmpv-2.dll"
        }
        # 先验再放进去：放进去再验，失败就留下一个错的 DLL，下一次调用会以为「在」。
        $have = Get-Sha256 $extracted
        if ($have -ne $wantDll) { throw "libmpv sha256 mismatch: got '$($have.ToLower())'" }

        New-Item -ItemType Directory -Force -Path (Split-Path -Parent $Dll) | Out-Null
        Move-Item -LiteralPath $extracted -Destination $Dll -Force
    } finally {
        Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue
    }

    Write-Output "libmpv ok: $Dll  $(Get-Size $Dll)"
}

try {
    Invoke-Fetch
} catch {
    [Console]::Error.WriteLine($_.Exception.Message)
    exit 1
}