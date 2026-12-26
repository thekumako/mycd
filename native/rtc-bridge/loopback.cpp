#define NOMINMAX
#include <windows.h>
#include <audioclient.h>
#include <audioclientactivationparams.h>
#include <mmdeviceapi.h>
#include <wrl.h>
#include <array>
#include <atomic>
#include <chrono>
#include <thread>
#include <system_error>
#include "agora_bridge.h"
#pragma comment(lib, "mmdevapi.lib")

namespace {
using namespace Microsoft::WRL;
using namespace std::chrono;
struct Event {
    HANDLE h=CreateEventW(nullptr,FALSE,FALSE,nullptr);
    ~Event(){if(h)CloseHandle(h);}
};
class Activated final : public RuntimeClass<RuntimeClassFlags<ClassicCom>, IActivateAudioInterfaceCompletionHandler, FtmBase> {
public:
    Event ready;
    HRESULT STDMETHODCALLTYPE ActivateCompleted(IActivateAudioInterfaceAsyncOperation*) override {
        return SetEvent(ready.h)?S_OK:HRESULT_FROM_WIN32(GetLastError());
    }
};
std::atomic<int> failure{0};
Event wake;
std::thread worker;
HRESULT capture(int mode,DWORD pid,HANDLE started,bool& running){
    AUDIOCLIENT_ACTIVATION_PARAMS params{};
    params.ActivationType=AUDIOCLIENT_ACTIVATION_TYPE_PROCESS_LOOPBACK;
    params.ProcessLoopbackParams.TargetProcessId=pid?pid:GetCurrentProcessId();
    params.ProcessLoopbackParams.ProcessLoopbackMode=pid?PROCESS_LOOPBACK_MODE_INCLUDE_TARGET_PROCESS_TREE:PROCESS_LOOPBACK_MODE_EXCLUDE_TARGET_PROCESS_TREE;
    PROPVARIANT prop{};
    prop.vt=VT_BLOB;
    prop.blob={sizeof(params),reinterpret_cast<BYTE*>(&params)};
    auto cb=Make<Activated>();
    if(!cb || !cb->ready.h)return E_OUTOFMEMORY;
    ComPtr<IActivateAudioInterfaceAsyncOperation> op;
    HRESULT hr=ActivateAudioInterfaceAsync(VIRTUAL_AUDIO_DEVICE_PROCESS_LOOPBACK,__uuidof(IAudioClient),&prop,cb.Get(),&op);
    if(FAILED(hr))return hr;
    if(WaitForSingleObject(cb->ready.h,5000)!=WAIT_OBJECT_0)return HRESULT_FROM_WIN32(ERROR_TIMEOUT);
    ComPtr<IUnknown> obj;
    HRESULT result;
    if(FAILED(hr=op->GetActivateResult(&result,&obj)))return hr;
    if(FAILED(result))return result;
    ComPtr<IAudioClient> client;
    if(FAILED(hr=obj.As(&client)))return hr;
    WAVEFORMATEX fmt{WAVE_FORMAT_PCM,2,48000,192000,4,16,0};
    if(FAILED(hr=client->Initialize(AUDCLNT_SHAREMODE_SHARED,AUDCLNT_STREAMFLAGS_LOOPBACK|AUDCLNT_STREAMFLAGS_EVENTCALLBACK,2000000,0,&fmt,nullptr)))return hr;
    Event ready;
    if(!ready.h)return HRESULT_FROM_WIN32(GetLastError());
    if(FAILED(hr=client->SetEventHandle(ready.h)))return hr;
    ComPtr<IAudioCaptureClient> reader;
    if(FAILED(hr=client->GetService(IID_PPV_ARGS(&reader))))return hr;
    if(FAILED(hr=client->Start()))return hr;
    running=true;
    SetEvent(started);
    auto push=mode==1?agora_push_audio:volc_push_audio;
    HANDLE handles[]={wake.h,ready.h};
    // WASAPI packets vary in size. Both RTC SDKs receive one stereo packet every 10 ms.
    std::array<int16_t,960*12> ring{};
    size_t head=0,count=0;
    auto due=steady_clock::now()+milliseconds(10);
    auto startDeadline=due+seconds(1);
    for(;;){
        auto wait=ceil<milliseconds>(due-steady_clock::now()).count();
        DWORD got=WaitForMultipleObjects(2,handles,FALSE,wait>0?DWORD(wait):0);
        if(got==WAIT_OBJECT_0)return client->Stop();
        if(got==WAIT_FAILED)return HRESULT_FROM_WIN32(GetLastError());
        if(got==WAIT_OBJECT_0+1){
            for(;;){
                UINT32 frames=0;
                if(FAILED(hr=reader->GetNextPacketSize(&frames)))return hr;
                if(!frames)break;
                BYTE* data=nullptr;
                DWORD flags;
                if(FAILED(hr=reader->GetBuffer(&data,&frames,&flags,nullptr,nullptr)))return hr;
                if(hr==AUDCLNT_S_BUFFER_EMPTY)break;
                const auto pcm=reinterpret_cast<const int16_t*>(data);
                for(size_t i=0;i<frames*2;i++){
                    if(count==ring.size()){head=(head+1)%ring.size();count--;}
                    ring[(head+count++)%ring.size()]=(!pcm||(flags&AUDCLNT_BUFFERFLAGS_SILENT))?0:pcm[i];
                }
                if(FAILED(hr=reader->ReleaseBuffer(frames)))return hr;
            }
        }
        if(steady_clock::now()<due)continue;
        int16_t packet[960]{};
        for(int i=0;i<960&&count;i++,count--){
            packet[i]=ring[head];
            head=(head+1)%ring.size();
        }
        int raw=0;
        int rc=push(packet,480,&raw);
        // VolcEngine can report kReturnStatusWrongState while publishScreen is pending.
        const bool starting=mode==2&&raw==-3&&steady_clock::now()<startDeadline;
        if(rc&&rc!=SHARE_ERR_STATE&&!starting)return raw?raw:rc;
        due+=milliseconds(10);
        if(due<steady_clock::now())due=steady_clock::now()+milliseconds(10);
    }
}
}
extern "C" __declspec(dllexport) int cd_loop_error(){return failure.exchange(0);}
extern "C" __declspec(dllexport) int cd_loop(int mode,uint64_t hwnd){
    if(worker.joinable()){SetEvent(wake.h);worker.join();}
    failure=0;
    if(!mode)return 0;
    DWORD pid=0;
    if(hwnd&&(!GetWindowThreadProcessId(reinterpret_cast<HWND>(hwnd),&pid)||!pid||pid==GetCurrentProcessId()))return E_INVALIDARG;
    Event started;
    if(!wake.h||!started.h)return E_OUTOFMEMORY;
    ResetEvent(wake.h);
    try {
        worker=std::thread([mode,pid,h=started.h]{
            bool running=false;
            HRESULT hr=CoInitializeEx(nullptr,COINIT_MULTITHREADED);
            if(SUCCEEDED(hr)){
                hr=capture(mode,pid,h,running);
                CoUninitialize();
            }
            if(hr!=S_OK)failure=hr;
            if(!running)SetEvent(h);
        });
    }catch(const std::system_error& e){return HRESULT_FROM_WIN32(e.code().value());}
    WaitForSingleObject(started.h,INFINITE);
    int rc=failure.load();
    if(rc)worker.join();
    return rc;
}
