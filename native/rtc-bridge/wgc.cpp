#define NOMINMAX
#include "wgc.h"
#include <d3d11_4.h>
#include <windows.graphics.capture.interop.h>
#include <windows.graphics.directx.direct3d11.interop.h>
#include <winrt/Windows.Foundation.h>
#include <winrt/Windows.Graphics.Capture.h>
#include <winrt/Windows.Graphics.DirectX.Direct3D11.h>
#include <atomic>
#include <chrono>
#include <condition_variable>
#include <mutex>
#include <thread>
#include "agora_internal.h"

#pragma comment(lib, "windowsapp.lib")
#pragma comment(lib, "d3d11.lib")

namespace wgc {
namespace {
using namespace winrt;
using namespace winrt::Windows::Graphics::Capture;
using namespace winrt::Windows::Graphics::DirectX;
using namespace std::chrono;
using SurfaceAccess = ::Windows::Graphics::DirectX::Direct3D11::IDirect3DDxgiInterfaceAccess;

struct Output {
    int width, height, fps;
    uint64_t revision;
};
std::mutex config_lock;
Output config{};
std::atomic<bool> running{false};
std::atomic<uint32_t> published{agora_internal::kInvalidTrack};
std::thread worker;
// 失败事件在采集线程上同步回调，Rust 在回调返回前读取调用名。
thread_local const char* operation = "WGC";

std::mutex previewMutex;
com_ptr<ID3D11Texture2D> previewInput;
std::atomic<bool> previewEnabled{false};
thread_local com_ptr<IDXGISwapChain> previewChain;
thread_local com_ptr<ID3D11Texture2D> previewBuffer;
thread_local UINT previewWidth, previewHeight;
}

void preview(bool enable) { previewEnabled = enable; }
bool preview_active() { return previewEnabled; }

HRESULT draw_preview(HWND canvas, int& width, int& height) {
    if (!canvas) {
        previewBuffer = nullptr;
        previewChain = nullptr;
        return S_OK;
    }
    if (!previewEnabled) return S_FALSE;
    com_ptr<ID3D11Texture2D> input;
    {
        std::lock_guard guard(previewMutex);
        input = previewInput;
    }
    if (!input) return S_FALSE;
    D3D11_TEXTURE2D_DESC desc{};
    input->GetDesc(&desc);
    com_ptr<ID3D11Device> gpu;
    input->GetDevice(gpu.put());
    try {
        if (!previewChain || desc.Width != previewWidth || desc.Height != previewHeight) {
            previewBuffer = nullptr;
            if (!previewChain) {
                com_ptr<IDXGIAdapter> adapter;
                check_hresult(gpu.as<IDXGIDevice>()->GetAdapter(adapter.put()));
                com_ptr<IDXGIFactory> factory;
                check_hresult(adapter->GetParent(__uuidof(IDXGIFactory), factory.put_void()));
                DXGI_SWAP_CHAIN_DESC sc{};
                sc.BufferDesc.Width = desc.Width;
                sc.BufferDesc.Height = desc.Height;
                sc.BufferDesc.Format = desc.Format;
                sc.SampleDesc.Count = 1;
                sc.BufferUsage = DXGI_USAGE_RENDER_TARGET_OUTPUT;
                sc.BufferCount = 2;
                sc.OutputWindow = canvas;
                sc.Windowed = TRUE;
                sc.SwapEffect = DXGI_SWAP_EFFECT_DISCARD;
                check_hresult(factory->CreateSwapChain(gpu.get(), &sc, previewChain.put()));
                check_hresult(factory->MakeWindowAssociation(canvas, DXGI_MWA_NO_ALT_ENTER));
            } else {
                check_hresult(previewChain->ResizeBuffers(2, desc.Width, desc.Height, desc.Format, 0));
            }
            check_hresult(previewChain->GetBuffer(0, __uuidof(ID3D11Texture2D), previewBuffer.put_void()));
            previewWidth = desc.Width;
            previewHeight = desc.Height;
        }
        width = static_cast<int>(desc.Width);
        height = static_cast<int>(desc.Height);
        com_ptr<ID3D11DeviceContext> context;
        gpu->GetImmediateContext(context.put());
        context->CopyResource(previewBuffer.get(), input.get());
        HRESULT rc = previewChain->Present(0, DXGI_PRESENT_DO_NOT_WAIT);
        return rc == DXGI_ERROR_WAS_STILL_DRAWING ? S_FALSE : rc;
    } catch (hresult_error const& e) {
        return e.code().value;
    }
}

namespace {
struct Processor {
    com_ptr<ID3D11Device> device;
    com_ptr<ID3D11DeviceContext> context;
    com_ptr<ID3D11VideoDevice> video;
    com_ptr<ID3D11VideoContext> video_context;
    com_ptr<ID3D11VideoProcessorEnumerator> formats;
    com_ptr<ID3D11VideoProcessor> processor;
    com_ptr<ID3D11Texture2D> input;
    com_ptr<ID3D11VideoProcessorInputView> view;
    com_ptr<ID3D11Texture2D> textures[3], staging;
    com_ptr<ID3D11VideoProcessorOutputView> outputs[3];
    int next = 0;
    int width = 0, height = 0;
    Output target{};

    Processor() {
        operation = "D3D11CreateDevice";
        check_hresult(D3D11CreateDevice(nullptr, D3D_DRIVER_TYPE_HARDWARE, nullptr,
            D3D11_CREATE_DEVICE_BGRA_SUPPORT | D3D11_CREATE_DEVICE_VIDEO_SUPPORT, nullptr, 0,
            D3D11_SDK_VERSION, device.put(), nullptr, context.put()));
        operation = "QueryInterface(ID3D11Multithread)";
        context.as<ID3D11Multithread>()->SetMultithreadProtected(TRUE);
        operation = "QueryInterface(ID3D11VideoDevice)";
        video = device.as<ID3D11VideoDevice>();
        operation = "QueryInterface(ID3D11VideoContext)";
        video_context = context.as<ID3D11VideoContext>();
    }

    void reset(int w, int h, Output out) {
        D3D11_VIDEO_PROCESSOR_CONTENT_DESC desc{};
        desc.InputFrameFormat = D3D11_VIDEO_FRAME_FORMAT_PROGRESSIVE;
        desc.InputFrameRate = desc.OutputFrameRate = {static_cast<UINT>(out.fps), 1};
        desc.InputWidth = w;
        desc.InputHeight = h;
        desc.OutputWidth = out.width;
        desc.OutputHeight = out.height;
        desc.Usage = D3D11_VIDEO_USAGE_OPTIMAL_SPEED;
        formats = nullptr;
        processor = nullptr;
        operation = "CreateVideoProcessorEnumerator";
        check_hresult(video->CreateVideoProcessorEnumerator(&desc, formats.put()));
        UINT support = 0;
        operation = "CheckVideoProcessorFormat(BGRA 输入)";
        check_hresult(formats->CheckVideoProcessorFormat(DXGI_FORMAT_B8G8R8A8_UNORM, &support));
        if (!(support & D3D11_VIDEO_PROCESSOR_FORMAT_SUPPORT_INPUT)) throw hresult_error(DXGI_ERROR_UNSUPPORTED);
        operation = "CheckVideoProcessorFormat(NV12 输出)";
        check_hresult(formats->CheckVideoProcessorFormat(DXGI_FORMAT_NV12, &support));
        if (!(support & D3D11_VIDEO_PROCESSOR_FORMAT_SUPPORT_OUTPUT)) throw hresult_error(DXGI_ERROR_UNSUPPORTED);
        operation = "CreateVideoProcessor";
        check_hresult(video->CreateVideoProcessor(formats.get(), 0, processor.put()));
        video_context->VideoProcessorSetStreamFrameFormat(processor.get(), 0, desc.InputFrameFormat);
        video_context->VideoProcessorSetStreamAutoProcessingMode(processor.get(), 0, FALSE);
        D3D11_VIDEO_PROCESSOR_COLOR_SPACE color{};
        color.YCbCr_Matrix = 1;
        color.Nominal_Range = D3D11_VIDEO_PROCESSOR_NOMINAL_RANGE_0_255;
        video_context->VideoProcessorSetStreamColorSpace(processor.get(), 0, &color);
        color.Nominal_Range = D3D11_VIDEO_PROCESSOR_NOMINAL_RANGE_16_235;
        video_context->VideoProcessorSetOutputColorSpace(processor.get(), &color);
        D3D11_TEXTURE2D_DESC tex{};
        tex.Width = w;
        tex.Height = h;
        tex.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
        tex.MipLevels = tex.ArraySize = tex.SampleDesc.Count = 1;
        tex.BindFlags = D3D11_BIND_RENDER_TARGET;
        input = nullptr;
        view = nullptr;
        operation = "CreateTexture2D(BGRA 输入)";
        check_hresult(device->CreateTexture2D(&tex, nullptr, input.put()));
        D3D11_VIDEO_PROCESSOR_INPUT_VIEW_DESC iv{};
        iv.ViewDimension = D3D11_VPIV_DIMENSION_TEXTURE2D;
        operation = "CreateVideoProcessorInputView";
        check_hresult(video->CreateVideoProcessorInputView(input.get(), formats.get(), &iv, view.put()));
        D3D11_VIDEO_PROCESSOR_OUTPUT_VIEW_DESC ov{};
        ov.ViewDimension = D3D11_VPOV_DIMENSION_TEXTURE2D;
        tex.Width = out.width;
        tex.Height = out.height;
        staging = nullptr;
        tex.Format = DXGI_FORMAT_NV12;
        tex.BindFlags = D3D11_BIND_RENDER_TARGET;
        for (int i = 0; i < 3; ++i) {
            outputs[i] = nullptr;
            textures[i] = nullptr;
            operation = "CreateTexture2D(NV12 输出)";
            check_hresult(device->CreateTexture2D(&tex, nullptr, textures[i].put()));
            operation = "CreateVideoProcessorOutputView";
            check_hresult(video->CreateVideoProcessorOutputView(textures[i].get(), formats.get(), &ov, outputs[i].put()));
        }
        width = w;
        height = h;
        target = out;
    }

    int readback(ID3D11Texture2D* texture, PushNV12 push) {
        if (!staging) {
            D3D11_TEXTURE2D_DESC desc{};
            texture->GetDesc(&desc);
            desc.Usage = D3D11_USAGE_STAGING;
            desc.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
            desc.BindFlags = 0;
            operation = "CreateTexture2D(NV12 readback)";
            check_hresult(device->CreateTexture2D(&desc, nullptr, staging.put()));
        }
        context->CopyResource(staging.get(), texture);
        D3D11_MAPPED_SUBRESOURCE data{};
        operation = "Map(NV12)";
        check_hresult(context->Map(staging.get(), 0, D3D11_MAP_READ, 0, &data));
        int rc = push(static_cast<const uint8_t*>(data.pData), data.RowPitch, target.width, target.height);
        context->Unmap(staging.get(), 0);
        return rc;
    }

    ID3D11Texture2D* convert(ID3D11Texture2D* source, int w, int h, Output out) {
        if (width != w || height != h || target.width != out.width || target.height != out.height ||
            target.fps != out.fps) reset(w, h, out);
        context->CopyResource(input.get(), source);
        if (previewInput.get() != input.get()) {
            std::lock_guard guard(previewMutex);
            previewInput = input;
        }
        D3D11_VIDEO_PROCESSOR_STREAM stream{};
        stream.Enable = TRUE;
        stream.pInputSurface = view.get();
        int i = next;
        next = (next + 1) % 3;
        operation = "VideoProcessorBlt";
        check_hresult(video_context->VideoProcessorBlt(processor.get(), outputs[i].get(), 0, 1, &stream));
        return textures[i].get();
    }
};

void close_frame(const Direct3D11CaptureFrame& frame) {
    operation = "Direct3D11CaptureFrame::Close";
    frame.Close();
}

struct Inbox {
    std::mutex lock;
    std::condition_variable changed;
    Direct3D11CaptureFrame latest{nullptr};
    int count = 0;
    HRESULT failure = S_OK;
    bool paused = false;
};

void capture(bool window, uint64_t id, Notify notify, PushNV12 push) {
    operation = "GraphicsCaptureSession::IsSupported";
    if (!GraphicsCaptureSession::IsSupported()) throw hresult_error(E_NOTIMPL);
    Processor gpu;
    com_ptr<IInspectable> inspectable;
    operation = "CreateDirect3D11DeviceFromDXGIDevice";
    check_hresult(CreateDirect3D11DeviceFromDXGIDevice(gpu.device.as<IDXGIDevice>().get(), inspectable.put()));
    operation = "QueryInterface(IDirect3DDevice)";
    auto device = inspectable.as<Direct3D11::IDirect3DDevice>();
    operation = "GetActivationFactory(GraphicsCaptureItem)";
    auto factory = get_activation_factory<GraphicsCaptureItem, IGraphicsCaptureItemInterop>();
    GraphicsCaptureItem item{nullptr};
    const auto iid = guid_of<GraphicsCaptureItem>();
    HWND hwnd = window ? reinterpret_cast<HWND>(id) : nullptr;
    operation = window ? "CreateForWindow" : "CreateForMonitor";
    check_hresult(window ? factory->CreateForWindow(hwnd, iid, put_abi(item))
                         : factory->CreateForMonitor(reinterpret_cast<HMONITOR>(id), iid, put_abi(item)));
    operation = "GraphicsCaptureItem::Size";
    auto size = item.Size();
    constexpr auto format = DirectXPixelFormat::B8G8R8A8UIntNormalized;
    operation = "Direct3D11CaptureFramePool::CreateFreeThreaded";
    auto pool = Direct3D11CaptureFramePool::CreateFreeThreaded(device, format, 3, size);
    operation = "CreateCaptureSession";
    auto session = pool.CreateCaptureSession(item);
    auto closed = std::make_shared<std::atomic<bool>>(false);
    operation = "GraphicsCaptureItem::Closed";
    auto revoke = item.Closed(auto_revoke, [closed](auto&&, auto&&) { *closed = true; });
    auto inbox = std::make_shared<Inbox>();
    auto arrived = pool.FrameArrived(auto_revoke, [inbox](auto const& sender, auto const&) {
        std::lock_guard guard(inbox->lock);
        if (inbox->paused) return;
        try {
            if (auto frame = sender.TryGetNextFrame()) {
                if (inbox->latest) inbox->latest.Close();
                inbox->latest = std::move(frame);
                ++inbox->count;
            }
        } catch (hresult_error const& e) {
            inbox->failure = e.code().value;
        }
        inbox->changed.notify_one();
    });
    int pushes = 0;
    auto sample = steady_clock::now();
    auto timing = session.try_as<IGraphicsCaptureSession5>();
    const auto defaultInterval = timing ? timing.MinUpdateInterval() : winrt::Windows::Foundation::TimeSpan{};
    int captureFps = 0;
    auto updateTiming = [&](int fps) {
        if (!timing || captureFps == fps) return;
        // WGC 默认间隔接近 60 帧的整帧预算，错过一次桌面刷新就会拖迟下一帧。
        const auto wanted = fps > 30 ? (std::min)(defaultInterval, winrt::Windows::Foundation::TimeSpan{milliseconds(8)})
                                     : defaultInterval;
        operation = "GraphicsCaptureSession::MinUpdateInterval";
        if (timing.MinUpdateInterval() != wanted) timing.MinUpdateInterval(wanted);
        captureFps = fps;
    };
    {
        std::lock_guard guard(config_lock);
        updateTiming(config.fps);
    }
    operation = "StartCapture";
    session.StartCapture();
    bool ready = false, submitted = false, minimized = false;
    winrt::handle timer{CreateWaitableTimerExW(nullptr,nullptr,CREATE_WAITABLE_TIMER_HIGH_RESOLUTION,TIMER_ALL_ACCESS)};
    auto due = steady_clock::now();
    auto lastPush = due;
    int64_t lastTimestamp = 0;
    int maxGap=0, maxSubmit=0;
    // 纹理由 Processor 持有，下一次转换或重建帧池前失效。
    struct IdleFrame {
        ID3D11Texture2D* texture;
        uint32_t track;
        Output output;
    } idle{};
    auto submit = [&](ID3D11Texture2D* texture, uint32_t track, Output out, bool repeat) {
        const auto begin = steady_clock::now();
        if (submitted) maxGap = (std::max)(maxGap, int(duration_cast<milliseconds>(begin - lastPush).count()));
        lastPush = begin;
        if (!repeat) {
            const auto interval = microseconds(1000000 / out.fps);
            due = (std::max)(due + interval, begin + interval * 9 / 10);
        }
        operation = "pushVideoFrame";
        int rc;
        if (push) {
            rc = gpu.readback(texture, push);
        } else {
            using namespace agora::media::base;
            ExternalVideoFrame raw;
            raw.type = ExternalVideoFrame::VIDEO_BUFFER_TEXTURE;
            raw.format = VIDEO_TEXTURE_ID3D11TEXTURE2D;
            raw.stride = out.width;
            raw.height = out.height;
            raw.d3d11Texture2d = texture;
            raw.timestamp = agora_internal::g_engine->getCurrentMonotonicTimeInMs();
            // 补帧和恢复后的首帧可能落在 SDK 时钟的同一毫秒。
            if (raw.timestamp <= lastTimestamp) raw.timestamp = lastTimestamp + 1;
            lastTimestamp = raw.timestamp;
            rc = agora_internal::g_media->pushVideoFrame(&raw, track);
        }
        if (rc != 0) {
            notify(SHARE_EV_VIDEO_STATE, 3, rc, 1, 0);
            return false;
        }
        maxSubmit = (std::max)(maxSubmit, int(duration_cast<milliseconds>(steady_clock::now() - begin).count()));
        ++pushes;
        if (!submitted) {
            submitted = true;
            notify(SHARE_EV_WGC_SUBMITTED, 0, 0, 0, 0);
        }
        return true;
    };
    while (running) {
        if (*closed || (window && !IsWindow(hwnd))) {
            notify(SHARE_EV_SOURCE_GONE, 0, 0, 0, 0);
            break;
        }
        if (window && minimized != !!IsIconic(hwnd)) {
            minimized = !minimized;
            idle = {};
            notify(SHARE_EV_PAUSED, minimized, 0, 0, 0);
        }
        Direct3D11CaptureFrame frame{nullptr};
        int captured = 0;
        steady_clock::time_point now;
        {
            std::unique_lock guard(inbox->lock);
            inbox->changed.wait_for(guard, milliseconds(100), [&] {
                return inbox->latest || FAILED(inbox->failure);
            });
            if (inbox->latest && !minimized && due>steady_clock::now()) {
                LARGE_INTEGER delay{};
                delay.QuadPart = (std::min)(-1LL, duration_cast<nanoseconds>(steady_clock::now()-due).count()/100);
                if(timer && SetWaitableTimer(timer.get(), &delay, 0, nullptr, nullptr, FALSE)){
                    guard.unlock();
                    if(WaitForSingleObject(timer.get(), INFINITE)!=WAIT_OBJECT_0) throw_last_error();
                    guard.lock();
                } else {
                    inbox->changed.wait_until(guard, due, [&] { return FAILED(inbox->failure); });
                }
            }
            operation = "FrameArrived";
            check_hresult(inbox->failure);
            frame = std::move(inbox->latest);
            now = steady_clock::now();
            if (now - sample >= seconds(1)) {
                captured = inbox->count;
                inbox->count = 0;
            }
        }
        const auto elapsed = duration_cast<milliseconds>(now - sample).count();
        if (elapsed >= 1000) {
            notify(SHARE_EV_WGC_RATE, int(captured * 1000LL / elapsed), int(pushes * 1000LL / elapsed), maxGap, maxSubmit);
            maxGap=maxSubmit=0;
            pushes = 0;
            sample = now;
        }
        if (!frame) {
            // 静止窗口可能不再触发 FrameArrived，给后来订阅的观众保留编码输入。
            if (!idle.texture || now - lastPush < milliseconds(400)) continue;
            if (!running || *closed || published != idle.track || (window && (!IsWindow(hwnd) || IsIconic(hwnd)))) {
                idle = {};
                continue;
            }
            operation = "GraphicsCaptureItem::Size";
            const auto current = item.Size();
            if (current.Width != size.Width || current.Height != size.Height) {
                idle = {};
                continue;
            }
            {
                std::lock_guard guard(config_lock);
                if (idle.output.revision != config.revision) {
                    idle = {};
                    continue;
                }
            }
            if (!submit(idle.texture, idle.track, idle.output, true)) break;
            continue;
        }
        idle = {};
        if (minimized || !running) {
            close_frame(frame);
            continue;
        }
        operation = "ContentSize";
        const auto current = frame.ContentSize();
        if (current.Width < 2 || current.Height < 2) {
            close_frame(frame);
            continue;
        }
        if (size.Width != current.Width || size.Height != current.Height) {
            close_frame(frame);
            size = current;
            operation = "Direct3D11CaptureFramePool::Recreate";
            {
                std::lock_guard guard(inbox->lock);
                inbox->paused = true;
                if (inbox->latest) close_frame(inbox->latest);
                inbox->latest = nullptr;
            }
            pool.Recreate(device, format, 3, size);
            {
                std::lock_guard guard(inbox->lock);
                inbox->paused = false;
            }
            notify(SHARE_EV_SIZE_CHANGED, size.Width, size.Height, 0, 0);
            continue;
        }
        if (!ready) {
            notify(SHARE_EV_FIRST_FRAME, size.Width, size.Height, 0, 0);
            ready = true;
            // 静止窗口可能不再产生新帧，等发布完成后再交出第一帧。
            while (running && published == agora_internal::kInvalidTrack && !*closed) {
                std::this_thread::sleep_for(milliseconds(5));
            }
            if (!running || *closed) {
                close_frame(frame);
                if (*closed) notify(SHARE_EV_SOURCE_GONE, 0, 0, 0, 0);
                break;
            }
        }
        Output out;
        {
            std::lock_guard guard(config_lock);
            out = config;
        }
        updateTiming(out.fps);
        const uint32_t track = published.load();
        if (track != agora_internal::kInvalidTrack && out.width > 0) {
            com_ptr<ID3D11Texture2D> src;
            operation = "Surface::GetInterface(ID3D11Texture2D)";
            check_hresult(frame.Surface().as<SurfaceAccess>()->GetInterface(__uuidof(ID3D11Texture2D), src.put_void()));
            auto* texture = gpu.convert(src.get(), size.Width, size.Height, out);
            gpu.context->Flush();
            if (!submit(texture, track, out, false)) {
                close_frame(frame);
                break;
            }
            if (!push) idle = {texture, track, out};
        }
        close_frame(frame);
    }
    arrived.revoke();
    {
        std::lock_guard guard(inbox->lock);
        inbox->paused = true;
        if (inbox->latest) close_frame(inbox->latest);
    }
    operation = "GraphicsCaptureSession::Close";
    session.Close();
    operation = "Direct3D11CaptureFramePool::Close";
    pool.Close();
}
}

const char* last_operation() { return operation; }

int start(bool window, uint64_t id, int fps, Notify notify, PushNV12 push) {
    if (fps <= 0) return E_INVALIDARG;
    configure(0, 0, fps);
    running = true;
    try {
        worker = std::thread([=] {
            try {
                operation = "init_apartment";
                winrt::init_apartment(winrt::apartment_type::multi_threaded);
                struct Apartment { ~Apartment() { winrt::uninit_apartment(); } } cleanup;
                capture(window, id, notify, push);
            } catch (winrt::hresult_error const& e) {
                notify(SHARE_EV_VIDEO_STATE, 3, e.code().value, 1, 0);
            }
        });
    } catch (std::system_error const& e) {
        running = false;
        return e.code().value();
    }
    return 0;
}

void configure(int width, int height, int fps) {
    std::lock_guard guard(config_lock);
    config = {width, height, fps, config.revision + 1};
}

void publish(uint32_t track) { published = track; }

void stop() {
    running = false;
    if (worker.joinable()) worker.join();
    std::lock_guard guard(previewMutex);
    previewEnabled = false;
    previewInput = nullptr;
    published = agora_internal::kInvalidTrack;
}
}

extern "C" const char* agora_wgc_operation() { return wgc::last_operation(); }
