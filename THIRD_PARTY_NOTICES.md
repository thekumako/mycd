# 许可与第三方来源

mycd 的项目代码采用 GNU GPL v3.0 only（SPDX: GPL-3.0-only），完整条款见 LICENSE。第三方代码保留各自的版权声明与许可证。

## cdapp

项目上游：https://github.com/peter2500zz/cdapp

本地参考源码的 origin：https://github.com/mistyry/cdapp

native/denoise/lib.rs 和 native/denoise/wasm.rs 改编自 cdapp 的 src-tauri/src/audio/denoise.rs 和 src-tauri/src/audio/denoise/wasm.rs，采用 GPL v3。原有来源注释保留在文件内。

## RNNoise

native/rnnoise 保留了 Mozilla、Jean-Marc Valin、Xiph.Org Foundation 和 Mark Borgerding 的版权声明。许可全文见 native/rnnoise/COPYING；源文件中的其他版权声明同样保留。

上游：https://github.com/xiph/rnnoise

## Emojibase

internal/app/emoji.json 使用 emojibase-data/zh/compact.json 数据，采用 MIT 许可证。数据文件内保留了 Miles Johnson 的版权声明与完整许可文本。

上游：https://github.com/milesj/emojibase

## 构建依赖

Go 和 Rust 依赖版本分别记录在 go.mod、go.sum、native/denoise/Cargo.toml 和 native/denoise/Cargo.lock 中，各依赖适用其自身许可证。

原生媒体库还使用 Opus、miniaudio、Agora RTC SDK 和 VolcEngine RTC SDK。SDK 文件、AI 降噪 WASM 模型及生成的内嵌资源不包含在源码仓库中，构建时由使用者提供；本项目的 GPL 声明不改变这些组件的许可条款。

- Opus：https://opus-codec.org/
- miniaudio：https://github.com/mackron/miniaudio
- Agora SDK 示例及头文件：https://github.com/AgoraIO/API-Examples
- VolcEngine RTC SDK：https://github.com/volcengine/VolcEngineRTC

分发包含第三方组件的构建产物时，需要遵守相应组件的许可证及分发条款。
