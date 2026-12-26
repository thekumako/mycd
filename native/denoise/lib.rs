// Adapted from cdapp/src-tauri/src/audio/denoise.rs and denoise/wasm.rs.
use std::sync::OnceLock;
use wasmtime::{Engine, Module};
mod wasm;

const BLOCK: usize = 128;
static MODULE: OnceLock<(Engine, Module)> = OnceLock::new();

#[unsafe(no_mangle)]
pub extern "C" fn ai_prepare() -> i32 {
    if MODULE.get().is_some() {
        return 0;
    }
    let engine = Engine::default();
    let module = match Module::new(&engine, include_bytes!(env!("CDAPP_MODEL"))) {
        Ok(module) => module,
        Err(_) => return -1,
    };
    if MODULE.set((engine, module)).is_err() {
        return -2;
    }
    0
}

pub struct Stream {
    model: wasm::Denoiser,
    samples: [f32; BLOCK],
    cursor: usize,
}
impl Stream {
    fn new() -> wasmtime::Result<Self> {
        Ok(Self {
            model: wasm::Denoiser::new()?,
            samples: [0.; BLOCK],
            cursor: 0,
        })
    }
    // Opus uses multiples of 480 samples. Delay one 128-sample block across calls.
    fn apply(&mut self, pcm: &mut [f32]) -> wasmtime::Result<()> {
        for v in pcm {
            let previous = self.samples[self.cursor];
            self.samples[self.cursor] = *v / 32768.;
            *v = previous * 32768.;
            self.cursor += 1;
            if self.cursor == BLOCK {
                self.cursor = 0;
                self.model.process(&mut self.samples)?;
            }
        }
        Ok(())
    }
}
#[unsafe(no_mangle)]
pub extern "C" fn ai_new() -> *mut Stream {
    match Stream::new() {
        Ok(s) => Box::into_raw(Box::new(s)),
        Err(_) => std::ptr::null_mut(),
    }
}
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ai_free(stream: *mut Stream) {
    unsafe {
        drop(Box::from_raw(stream));
    }
}
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ai_frame(stream: *mut Stream, samples: *mut f32) -> i32 {
    let s = unsafe { &mut *stream };
    let frame = unsafe { std::slice::from_raw_parts_mut(samples, 480) };
    match s.apply(frame) {
        Ok(()) => 0,
        Err(_) => -4,
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn real_noise() {
        assert_eq!(ai_prepare(), 0);
        let mut stream = Stream::new().unwrap();
        let info = stream.model.debug_state().unwrap();
        assert_eq!(info.0, 12);
        let mut seed = 1u32;
        let (mut input, mut output) = (0.0, 0.0);
        let started = std::time::Instant::now();
        for i in 0..300 {
            let mut block = [0f32; 480];
            for v in &mut block {
                seed = seed.wrapping_mul(1664525).wrapping_add(1013904223);
                *v = (seed as f32 / u32::MAX as f32 - 0.5) * 6553.6;
                if i >= 200 {
                    input += v.powi(2);
                }
            }
            stream.apply(&mut block).unwrap();
            if i >= 200 {
                output += block.iter().map(|v| v.powi(2)).sum::<f32>();
            }
        }
        eprintln!(
            "300 frames: {:?}, output/input energy {}",
            started.elapsed(),
            output / input
        );
        assert!(output < input / 4.0);
    }
}
