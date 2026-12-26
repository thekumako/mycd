#pragma once

#include <cstdint>
#include <windows.h>

namespace wgc {
using Notify = void (*)(int32_t, int32_t, int32_t, int32_t, int32_t);
using PushNV12 = int (*)(const uint8_t*, int, int, int);
int start(bool window, uint64_t id, int fps, Notify notify, PushNV12 push = nullptr);
void configure(int width, int height, int fps);
void publish(uint32_t track);
void preview(bool enable);
bool preview_active();
HRESULT draw_preview(HWND canvas, int& width, int& height);
void stop();
}
