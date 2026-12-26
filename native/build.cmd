@echo off
setlocal
cd /d "%~dp0"
if "%~1"=="" (echo Missing third-party SDK root. & exit /b 1)
if "%~2"=="" (echo Missing Opus source root. & exit /b 1)
if "%~3"=="" (echo Missing denoiser model path. & exit /b 1)
set "tp=%~f1"
set "opus=%~f2"
set "CDAPP_MODEL=%~f3"
set "generator=%~4"
set "vcvars=%~5"
if not defined vcvars (
 for /f "usebackq delims=" %%v in (`"%ProgramFiles(x86)%\Microsoft Visual Studio\Installer\vswhere.exe" -latest -products * -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath`) do set "vcvars=%%v\VC\Auxiliary\Build\vcvars64.bat"
)
if not defined vcvars (echo Visual Studio C++ Build Tools not found. & exit /b 1)
call "%vcvars%" || exit /b 1
set "volc=%tp%\VolcEngineRTC\Windows\3rd\Windows\VolcEngineRTC"
set "agora=%tp%\AgoraAPIExamples\Android\APIExample\agora-stream-encrypt\src\main\cpp\include\agora"
if not exist "%opus%\CMakeLists.txt" (echo Invalid Opus source directory: %opus% & exit /b 1)
if not exist "%volc%\include" (echo Missing VolcEngine SDK: %volc% & exit /b 1)
if not exist "%agora%" (echo Missing Agora SDK headers: %agora% & exit /b 1)
for /f "delims=" %%p in ('go env GOMODCACHE') do set "GOMODCACHE=%%p"
for /f "delims=" %%p in ('go env GOTMPDIR') do set "GOTMPDIR=%%p"
if not defined GOTMPDIR set "GOTMPDIR=%TEMP%"
if not exist "%GOMODCACHE%\github.com\gen2brain\malgo@v0.11.28\miniaudio.h" go mod download github.com/gen2brain/malgo@v0.11.28 || exit /b 1
set "libopus=%GOTMPDIR%\cdapp-opus"
if not exist "%libopus%\Release\opus.lib" (
 cmake -S "%opus%" -B "%libopus%" -G "%generator%" -A x64 -DOPUS_BUILD_TESTING=OFF -DOPUS_BUILD_PROGRAMS=OFF || exit /b 1
 cmake --build "%libopus%" --config Release --target opus --parallel 4 || exit /b 1
)
pwsh -NoProfile -Command "if((Get-FileHash -LiteralPath $env:CDAPP_MODEL -ErrorAction Stop).Hash -ne '0aedcf6b73202acb8a6d842b3ca2df6867b3c34ff74719458a4d5cd203f94bbb'){exit 1}" || exit /b 1
set "CARGO_TARGET_DIR=%CD%\denoise\target"
cargo +stable build --manifest-path denoise\Cargo.toml --locked --release -j 4 || exit /b 1
set "src=%CD%\rtc-bridge"
set "rn=%CD%\rnnoise"
set "dest=%CD%\.."
if not exist "%GOTMPDIR%\cdapp-native-rn" mkdir "%GOTMPDIR%\cdapp-native-rn"
cd /d "%GOTMPDIR%\cdapp-native-rn"
set "CL=/nologo /std:c++20 /EHsc /MD /O2 /utf-8 /I"%volc%\include" /I"%volc%\include\rtc" /I"%agora%" /I"%opus%\include" /I"%GOMODCACHE%\github.com\gen2brain\malgo@v0.11.28""
set CL=%CL% /I"%rn%\include" /D_USE_MATH_DEFINES /D_CRT_SECURE_NO_WARNINGS
set "CXXFLAGS=%CL%"
set "CL=%CL:/std:c++20=/std:c11%"
cl /c /MP4 /D_celt_lpc=rn__celt_lpc /Dcelt_fir=rn_celt_fir /Dcelt_iir=rn_celt_iir /D_celt_autocorr=rn__celt_autocorr /Dpitch_downsample=rn_pitch_downsample /Dcelt_pitch_xcorr=rn_celt_pitch_xcorr /Dpitch_search=rn_pitch_search /Dremove_doubling=rn_remove_doubling /Dopus_fft_alloc_arch_c=rn_opus_fft_alloc_arch_c /Dopus_fft_free_arch_c=rn_opus_fft_free_arch_c /Dopus_fft_free=rn_opus_fft_free /Dopus_fft_impl=rn_opus_fft_impl /Dopus_fft_c=rn_opus_fft_c /Dopus_ifft_c=rn_opus_ifft_c /Dopus_fft_alloc_twiddles=rn_opus_fft_alloc_twiddles /Dopus_fft_alloc=rn_opus_fft_alloc "%rn%\src\denoise.c" "%rn%\src\rnn.c" "%rn%\src\rnn_data.c" "%rn%\src\pitch.c" "%rn%\src\kiss_fft.c" "%rn%\src\celt_lpc.c" || exit /b 1
set "CL=%CXXFLAGS%"
cl /c /MP4 "%src%\*.cpp" || exit /b 1
link /nologo /DLL /OUT:"%dest%\cdapp-media.dll" *.obj "%CARGO_TARGET_DIR%\release\cdapp_denoise.lib" ws2_32.lib bcrypt.lib ntdll.lib userenv.lib dbghelp.lib synchronization.lib "%libopus%\Release\opus.lib" "%volc%\lib\x64\VolcEngineRTC.lib" /DELAYLOAD:VolcEngineRTC.dll delayimp.lib winmm.lib user32.lib gdi32.lib ole32.lib advapi32.lib shell32.lib uuid.lib runtimeobject.lib || exit /b 1

cd /d "%dest%"
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico mycd.ico -o mycd_windows_amd64.syso || exit /b 1
