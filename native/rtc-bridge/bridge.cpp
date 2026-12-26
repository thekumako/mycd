#define NOMINMAX
#include <windows.h>
#include <thread>
#include <mutex>
#include <deque>
#include <atomic>
#include "agora_bridge.h"
#include "viewer.h"
#include "gain.h"
#include "wgc.h"
#define API extern "C" __declspec(dllexport) int
int cd_agora_canvas(void* view);
int cd_volc_canvas(void* view);
void* cd_view=nullptr;
namespace {
struct Event {int kind,a,b,c,d;};
struct Lane {
    std::mutex lock;
    std::deque<Event> q;
    bool agora=false;
    std::vector<std::string> peers;
    bool changed=false;
    void clear(){std::lock_guard guard(lock);q.clear();peers.clear();changed=false;}
    void peer(int joined,const char* uid){
        if(!uid||!*uid)return;
        std::lock_guard guard(lock);
        auto i=std::find(peers.begin(),peers.end(),uid);
        if(joined&&i==peers.end()){peers.emplace_back(uid);changed=true;}
        else if(!joined&&i!=peers.end()){peers.erase(i);changed=true;}
    }
    void emit(Event e){
        std::lock_guard guard(lock);
        if(e.kind==22&&!q.empty()&&q.back().kind==22){q.back()=e;return;}
        if(q.size()>=128)q.pop_front();
        q.push_back(e);
    }
} push,watch;
void peer(void* ctx,int joined,const char* uid){static_cast<Lane*>(ctx)->peer(joined,uid);}
std::atomic<HWND> viewerRoot{};
void event(void* ctx,int k,int a,int b,int c,int d){
    auto lane=static_cast<Lane*>(ctx);
    if(lane==&watch&&(k==SHARE_WEV_STATS||k==29)){
        if(auto h=viewerRoot.load())PostMessageW(h,ShareViewer::setVideoSize,k==29?a:b,k==29?b:c);
    }
    if(lane==&push&&k==SHARE_EV_STATS&&c>0&&d>0&&!wgc::preview_active()){
        if(auto h=viewerRoot.load())PostMessageW(h,ShareViewer::setPreviewSize,c,d);
    }
    if(lane==&watch&&k==SHARE_WEV_PEERS_RESET){
        std::lock_guard guard(lane->lock);
        lane->peers.clear();lane->changed=true;
        return;
    }
    lane->emit({k,a,b,c,d});
}
std::mutex namesLock;
std::vector<std::wstring> pendingNames;
std::thread viewer;
std::mutex previewLock;
bool previewBound=false;
int bindPreview(void* view){
    return push.agora?cd_agora_canvas(view):cd_volc_canvas(view);
}
void detachPreview(){
    if(previewBound){
        bindPreview(nullptr);
        previewBound=false;
    }
}
void run(HANDLE ready,int gain,std::wstring title,HWND host){
    ShareViewer ui;
    ui.host=host;
    ui.local=gain<0;
    ui.gain=ui.local?0:gain;
    ui.names=[](){
        std::lock_guard guard(namesLock);
        return pendingNames;
    };
    ui.emit=[](int kind,int value){watch.emit({kind,value});};
    if(!ui.create(title.c_str())){SetEvent(ready);return;}
    if(!host&&ui.local&&!SetWindowDisplayAffinity(ui.root,0x11)){
        DestroyWindow(ui.root);
        SetEvent(ready);return;
    }
    if(ui.local){
        ui.drawPreview=wgc::draw_preview;
        SetTimer(ui.root,2,66,nullptr);
    }
    cd_view=ui.canvas;
    viewerRoot.store(ui.root);
    SetEvent(ready);
    if(!host)ShowWindow(ui.root,SW_SHOWNORMAL);
    MSG m;
    while(GetMessageW(&m,nullptr,0,0)>0){
        if(ui.input(m))continue;
        TranslateMessage(&m);DispatchMessageW(&m);
    }
    viewerRoot.store(nullptr);
}
void closeView(){
    if(auto h=viewerRoot.load())PostMessageW(h,ShareViewer::shutdown,0,0);
    if(viewer.joinable())viewer.join();
    cd_view=nullptr;
}
}
API cd_init(int agora,const uint16_t* path,uint32_t* err){
    if(agora)return agora_load(path,err);
    int rc=volc_start();return rc?rc:volc_load(path,err);
}
API cd_sources(volc_source* out,int cap){return volc_sources(out,cap);}
API cd_preview_open(){return volc_preview_open();}
API cd_preview_close(){volc_preview_close();return 0;}
API cd_thumbnail(int kind,uint64_t id,int max_w,int max_h,uint8_t* out,int* w,int* h){
    return volc_thumbnail(kind,id,max_w,max_h,out,w,h);
}
API cd_poll(int remote,Event* out){
    auto& lane=remote?watch:push;
    std::lock_guard guard(lane.lock);
    if(lane.q.empty()){
        if(!lane.changed)return 0;
        lane.changed=false;
        *out={26};
        return 1;
    }
    *out=lane.q.front();lane.q.pop_front();return 1;
}
API cd_audience(int remote,char* out,int capacity){
    auto& lane=remote?watch:push;
    std::lock_guard guard(lane.lock);
    int size=0;
    for(auto& id:lane.peers)size+=int(id.size())+1;
    if(size>capacity)return size;
    for(auto& id:lane.peers){
        memcpy(out,id.c_str(),id.size()+1);
        out+=id.size()+1;
    }
    return size;
}
API cd_viewer_names(const wchar_t* names){
    auto h=viewerRoot.load();
    if(!h)return -1;
    std::vector<std::wstring> next;
    for(auto s=names;*s;s+=wcslen(s)+1)next.emplace_back(s);
    {
        std::lock_guard guard(namesLock);
        pendingNames.swap(next);
    }
    return PostMessageW(h,ShareViewer::setAudience,0,0)?0:-2;
}
API cd_push(int agora,const volc_live* live,int capture,int* raw){
    std::lock_guard guard(previewLock);
    push.clear();push.agora=agora;
    return agora?agora_live_start(live,capture,event,peer,nullptr,&push,raw):volc_live_start(live,event,peer,&push,raw);
}
API cd_viewport(int x,int y,int w,int h){
    auto target=viewerRoot.load();
    if(!target)return -1;
    return PostMessageW(target,ShareViewer::setViewport,MAKELPARAM(x,y),MAKELPARAM(w,h))?0:-2;
}
API cd_viewer(int command,int value){
    auto h=viewerRoot.load();
    if(!h)return -1;
    UINT msg=command==1?ShareViewer::restoreView:command==2?ShareViewer::setStatus:command==3?ShareViewer::setVoice:ShareViewer::syncGain;
    return PostMessageW(h,msg,value,0)?0:-2;
}
API cd_local_view(HWND host){
    std::lock_guard guard(previewLock);
    if(viewer.joinable())return -1;
    watch.clear();
    auto ready=CreateEventW(nullptr,TRUE,FALSE,nullptr);if(!ready)return -2;
    viewer=std::thread(run,ready,-1,std::wstring(L"我的共享预览"),host);
    WaitForSingleObject(ready,INFINITE);CloseHandle(ready);
    if(!cd_view){closeView();return -2;}
    int rc=bindPreview(cd_view);
    if(rc){closeView();return rc;}
    previewBound=true;
    if(!wgc::preview_active())watch.emit({28});
    return 0;
}
API cd_watch(int agora,const volc_watch* w,int* raw,const wchar_t* title,HWND host){
    watch.clear();watch.agora=agora;
    auto ready=CreateEventW(nullptr,TRUE,FALSE,nullptr);if(!ready)return -2;
    viewer=std::thread(run,ready,w->volume,std::wstring(title),host);WaitForSingleObject(ready,INFINITE);CloseHandle(ready);
    if(!cd_view){closeView();return -2;}
    auto cfg=*w;
    cfg.volume=sdkGain(w->volume);
    int rc=agora?agora_watch_start(&cfg,event,nullptr,peer,nullptr,&watch,raw):volc_watch_start(&cfg,event,nullptr,peer,&watch,raw);
    if(rc)closeView();
    return rc;
}
API cd_stop(int remote){
    if(remote==1){if(watch.agora)agora_watch_stop();else volc_watch_stop();closeView();}
    else{
        std::lock_guard guard(previewLock);
        detachPreview();
        if(remote==2)closeView();
        else if(push.agora)agora_live_stop();else volc_live_stop();
    }
    return 0;
}
API cd_publish(int* raw){return push.agora?agora_publish(raw):volc_publish(raw);}
API cd_subscribe(int* raw){return watch.agora?0:volc_watch_subscribe(raw);}
API cd_gain(int gain,int* raw){gain=sdkGain(gain);return watch.agora?agora_watch_volume(gain,raw):volc_watch_volume(gain,raw);}
API cd_encoder(int w,int h,int fps,int kbps,int* raw){
    return push.agora?agora_encoder(w,h,fps,kbps,raw):volc_encoder(w,h,fps,kbps,raw);
}
API cd_low(int w,int h,int fps,int kbps,int* raw){return agora_low_stream(w,h,fps,kbps,raw);}
API cd_renew(int remote,const char* token,int* raw){
    if(remote)return watch.agora?agora_watch_token(token,raw):volc_watch_token(token,raw);
    return push.agora?agora_token(token,raw):volc_token(token,raw);
}
extern int cd_agora_visible(int);
extern int cd_volc_visible(int);
API cd_pause_video(int paused,int agora){return agora?cd_agora_visible(!paused):cd_volc_visible(!paused);}

