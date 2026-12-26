param(
    [Parameter(Mandatory)][string]$ThirdPartyRoot,
    [Parameter(Mandatory)][string]$OpusRoot,
    [string]$ModelPath = (Join-Path $env:APPDATA 'io.github.mistyry.cdapp\cache\denoise\ai_denoiser_module_simd.wasm'),
    [string]$VcVarsPath,
    [string]$CMakeGenerator = 'Visual Studio 18 2026',
    [string]$SdkRoot = (Join-Path $env:APPDATA 'io.github.mistyry.cdapp\cache'),
    [string]$Output = (Join-Path $PSScriptRoot 'dist\mycd.exe')
)
$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    $nativeArgs = @($ThirdPartyRoot, $OpusRoot, $ModelPath, $CMakeGenerator, $VcVarsPath)
    & (Join-Path $PSScriptRoot 'native\build.cmd') @nativeArgs
    if ($LASTEXITCODE) { throw "原生媒体库构建失败 $LASTEXITCODE" }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    if (-not ('MycdPack' -as [type])) {
        Add-Type -TypeDefinition @"
using System;
using System.ComponentModel;
using System.IO;
using System.Runtime.InteropServices;
public static class MycdPack {
    [DllImport("cabinet.dll", SetLastError=true)]
    static extern bool CreateCompressor(uint algorithm, IntPtr allocator, out IntPtr handle);
    [DllImport("cabinet.dll", SetLastError=true)]
    static extern bool Compress(IntPtr handle, byte[] input, UIntPtr len, byte[] output, UIntPtr capacity, out UIntPtr written);
    [DllImport("cabinet.dll", SetLastError=true)]
    static extern bool CloseCompressor(IntPtr handle);
    public static void Write(Stream input, Stream output) {
        const int block = 4 * 1024 * 1024;
        var src = new byte[block];
        var dst = new byte[block + 65536];
        IntPtr codec;
        if (!CreateCompressor(5, IntPtr.Zero, out codec)) throw new Win32Exception();
        try {
            int n;
            while ((n = input.Read(src, 0, block)) > 0) {
                UIntPtr size;
                if (!Compress(codec, src, (UIntPtr)n, dst, (UIntPtr)dst.Length, out size)) throw new Win32Exception();
                output.Write(BitConverter.GetBytes(n),0,4);
                output.Write(BitConverter.GetBytes(size.ToUInt32()),0,4);
                output.Write(dst,0,(int)size.ToUInt32());
            }
        } finally {
            if (!CloseCompressor(codec)) throw new Win32Exception();
        }
    }
}
"@
    }
    $sdk = [ordered]@{
        'agora/4.6.2.70/agora_rtc_sdk.dll' = '95c476b049912ff18d7f679d1313400f963bc4af93ed7189cb995f2c4eae88c8'
        'agora/4.6.2.70/libaosl.dll' = 'bf6763455b72c37c5755632ab281c54332515bf084b39b9f6c4fcb5d67a2c8a3'
        'agora/4.6.2.70/libagora-ffmpeg.dll' = 'aecedd6fd3071d710b8ea5b42a30a467c4f5ac1b60b98bccc8a0ceeef8a0ceee'
        'agora/4.6.2.70/libagora-soundtouch.dll' = '76b84d0b789baa107f84db6bea4e04a14b500550a75f601e49ad09b73b2fc080'
        'agora/4.6.2.70/libagora-fdkaac.dll' = 'e59fa9729f4a0ea7e982f66a31b30adc84b6966c512b890e44775d806f80ea6b'
        'agora/4.6.2.70/video_dec.dll' = 'cc62296cbef0f8b3d29027a460f6f36fd54336d44996fd03edf992c66320f89f'
        'agora/4.6.2.70/libagora_screen_capture_extension.dll' = 'fe3528ff71e89ad95d59b742f6ff7592560ec4363ee0c3cc20a4f41296a8bbf7'
        'agora/4.6.2.70/libagora-wgc.dll' = 'ab31628d4b7363cd9dffa62c078e20fc418952d9d1489675dc542dc8f31c2778'
        'volc/3.58.1.100/VolcEngineRTC.dll' = '53e7560b18169acca049c26dfeb6d8dcfeb314d5db9bb3486ee0958c46863fe7'
        'volc/3.58.1.100/RTCFFmpeg.dll' = '8ffac1b503230f9a68c2da7e8edb5c6d4653cb95b0392ca11934fc591f5c7b3b'
        'volc/3.58.1.100/openh264-4.dll' = 'eed5fee51178833c21b231e09822178d0d5fe5a73d24b20bdcba06498c7174a1'
        'volc/3.58.1.100/bytertc_fdk-aac_extension.dll' = '5d71e476b3899edca1a954bb623769204bf356146b6cadcb985264781ab47fdc'
        'volc/3.58.1.100/bytertc_ffmpeg_audio_extension.dll' = '405b333a0039854ec9348453b23ba39657154cf924a4c33ee39a3022e333544c'
        'volc/3.58.1.100/bytertc_nico_extension.dll' = 'd80bd58f2a58c389f2349a1f60d05613040bd8d91db7ac6ba76e27abed8a3100'
        'volc/3.58.1.100/bytertc_vp8codec_extension.dll' = '8d32be784ca7d25276894c36b0b8590212f586be22a7fa8daf8a8119bdd95c72'
        'volc/3.58.1.100/libEGL.dll' = '1f600b63100b609aaca7b169e75937e1bc31b1d27e95570f429a43ccf59c7c5e'
        'volc/3.58.1.100/libGLESv2.dll' = '6e50e17327a000b7088f69d4f1990d8a9e7690a235058af14e3fa1dba9f10707'
        'volc/3.58.1.100/AUDIO_MODEL/models/common_ainr.model' = 'a9d2fc07038ccfcb5fc90a6d8da8f05bd5b97a8a59c66b776aa048d9e1967390'
        'volc/3.58.1.100/AUDIO_MODEL/models/crn.model' = '3081aaf1665a72443989e600f79a61afd0a542d18ca0caaaca207e8de548af95'
        'volc/3.58.1.100/AUDIO_MODEL/models/fullbandnr.model' = 'c1fbb38314eb7ac969f2ec7af144f8b440f31527be0e08c2ed4b2897bfc6005e'
        'volc/3.58.1.100/AUDIO_MODEL/models/howlnr.model' = '1f0b01557bcc9e4d03b2177cf2276ecd2568b6a7ea7ae2308f21101ca650b13d'
        'volc/3.58.1.100/AUDIO_MODEL/models/quality_v1.model' = '98eaf4ec41e38545dacac9583be78de9f53e29defe083661f47ae423e9d1b24d'
        'volc/3.58.1.100/AUDIO_MODEL/models/rooms_v2.model' = '1118d5f66769e9efc50bc91f068dab7ed4036fd406856bc9298e3312030c77f7'
        'volc/3.58.1.100/AUDIO_MODEL/models/rooms_v3.model' = '08947e236e96e343ebe9793f4952ae265f6379bb2092469c0713320ba7e1b02f'
    }
    $files = [ordered]@{'cdapp-media.dll' = (Join-Path $PSScriptRoot 'cdapp-media.dll')}
    $hashes = [ordered]@{}
    foreach ($rel in $sdk.Keys) {
        $files[$rel] = Join-Path $SdkRoot $rel
    }
    foreach ($rel in $files.Keys) {
        $hash = (Get-FileHash -LiteralPath $files[$rel] -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($sdk.Contains($rel) -and $hash -ne $sdk[$rel]) { throw "SDK 文件校验失败 $rel" }
        $hashes[$rel] = $hash
    }
    $archive = Join-Path $PSScriptRoot 'internal\rtc\media.zip'
    $stream = [IO.File]::Open($archive,[IO.FileMode]::Create,[IO.FileAccess]::Write,[IO.FileShare]::None)
    try {
        $zip = [IO.Compression.ZipArchive]::new($stream,[IO.Compression.ZipArchiveMode]::Create,$true)
        try {
            foreach ($rel in $files.Keys) {
                $entry =  $zip.CreateEntry(($rel + ".lzms"),[IO.Compression.CompressionLevel]::NoCompression)
                $entry.LastWriteTime = [DateTimeOffset]::new(2000,1,1,0,0,0,[TimeSpan]::Zero)
                $dst = $entry.Open()
                try {
                    $src = [IO.File]::OpenRead($files[$rel])
                    try { [MycdPack]::Write($src, $dst) } finally { $src.Dispose() }
                } finally { $dst.Dispose() }
            }
        } finally { $zip.Dispose() }
    } finally { $stream.Dispose() }
    [IO.File]::WriteAllText((Join-Path $PSScriptRoot 'internal\rtc\media.json'),($hashes | ConvertTo-Json -Compress),[Text.UTF8Encoding]::new($false))
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent ([IO.Path]::GetFullPath($Output))) | Out-Null
    go build -trimpath -ldflags '-H=windowsgui -s -w' -o $Output .
    if ($LASTEXITCODE) { throw "Go 构建失败 $LASTEXITCODE" }
    Get-Item -LiteralPath $Output | Select-Object FullName,Length
} finally { Pop-Location }


