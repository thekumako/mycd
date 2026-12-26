#define NOMINMAX
#define MA_NO_ENCODING
#define MA_NO_ENGINE
#define MA_NO_RESOURCE_MANAGER
#define MA_NO_GENERATION
#define MINIAUDIO_IMPLEMENTATION
#include "miniaudio.h"
#include "opus.h"
#include "gain.h"
extern "C" {
#include "rnnoise.h"
}
#include <vector>
#include <windows.h>
#include "agora_bridge.h"
#include <algorithm>
#include <cmath>
#include <atomic>
#include <array>
#include <mutex>
#include <unordered_map>
#include <memory>
#define API extern "C" __declspec(dllexport) int

extern "C" {
struct AIStream;
int ai_prepare();
AIStream* ai_new();
void ai_free(AIStream*);
int ai_frame(AIStream*, float*);
}

namespace {
std::atomic<bool> useAI{false};
std::atomic<int> aiStatus{0};
struct Filter {
    std::unique_ptr<DenoiseState,decltype(&rnnoise_destroy)> rn{rnnoise_create(),rnnoise_destroy};
    std::unique_ptr<AIStream,decltype(&ai_free)> ai{nullptr,ai_free};

    float process(float* block, bool filter, bool gate){
        bool active=filter && useAI.load() && aiStatus.load()==1;
        if(!active)ai.reset();
        float speech=0;
        float clean[480];
        if(!active||gate)speech=rnnoise_process_frame(rn.get(),clean,block);
        if(active){
            if(!ai)ai.reset(ai_new());
            float tmp[480];
            std::copy_n(block,480,tmp);
            int rc=ai?ai_frame(ai.get(),tmp):-3;
            if(rc==0){
                std::copy_n(tmp,480,block);
                return speech;
            }
            aiStatus=rc;
            ai.reset();
            if(!gate)speech=rnnoise_process_frame(rn.get(),clean,block);
        }
        if(filter)std::copy_n(clean,480,block);
        return speech;
    }
};
template<size_t N> struct Ring {
    std::array<int16_t,N> buf{};
    size_t head=0, count=0;
    void push(const int16_t* in,size_t n){
        for(size_t i=0;i<n;i++){
            if(count==N){head=(head+1)%N;count--;}
            buf[(head+count++)%N]=in[i];
        }
    }
    int16_t pop(){
        if(!count)return 0;
        auto v=buf[head];head=(head+1)%N;count--;return v;
    }
};
struct Speaker {
    OpusDecoder* decoder=nullptr;
    Ring<11520> samples;
    ~Speaker(){if(decoder)opus_decoder_destroy(decoder);}
};
std::mutex mixLock,micLock,devicesLock;
std::vector<ma_device_info> devices[2];
ma_device_id chosen[2]{};
bool selected[2]{};
std::atomic<float> inputGain{1};
std::atomic<int> peakLevel{0};
std::atomic<bool> suppress{false},detectVoice{false};
int hangover=0;
std::unordered_map<uint32_t,float> gains;
std::unique_ptr<Filter> noise;
struct MicMonitor {
    Filter filter;
    Ring<9600> ready;
    float block[480];
    int used=0;
    std::mutex lock;

    void push(const int16_t* samples,unsigned n){
        while(n--){
            block[used++]=*samples++;
            if(used<480)continue;
            used=0;
            if(suppress.load())filter.process(block,true,false);
            float gain=inputGain.load(),peak=0;
            int16_t pcm[480];
            for(int i=0;i<480;++i){
                float v=std::clamp(block[i]*gain,-32768.f,32767.f);
                peak=std::max(peak,std::abs(v));
                pcm[i]=int16_t(v);
            }
            int value=int(peak*100/32768);
            int last=peakLevel.load();
            while(last<value&&!peakLevel.compare_exchange_weak(last,value)){}
            std::lock_guard guard(lock);
            ready.push(pcm,480);
        }
    }
};
std::unique_ptr<MicMonitor> monitor;
bool talkOpen=false;

std::unordered_map<uint32_t,std::shared_ptr<Speaker>> speakers;
std::unordered_map<uint32_t,std::shared_ptr<Filter>> filters;
std::mutex effectLock;
ma_device effectDevice;
bool effectActive=false;
std::vector<int16_t> notice;
size_t noticePos=0;
Ring<8640> mic;
OpusEncoder* enc=nullptr;
ma_device output,input;
bool playing=false, recording=false;
std::atomic<float> volume{1};
void playEffect(ma_device*,void* out,const void*,ma_uint32 n){
    auto pcm=static_cast<int16_t*>(out);
    std::lock_guard lock(effectLock);
    auto count=std::min<size_t>(n,notice.size()-noticePos);
    std::copy_n(notice.begin()+noticePos,count,pcm);
    noticePos+=count;
    std::fill(pcm+count,pcm+n,0);
}
void stopEffect(){
    if(effectActive){ma_device_uninit(&effectDevice);effectActive=false;}
    notice.clear();noticePos=0;
}
void play(ma_device*,void* out,const void*,ma_uint32 n){
    auto pcm=static_cast<int16_t*>(out);
    std::lock_guard lock(mixLock);
    float gain=volume.load();
    for(unsigned i=0;i<n;i++){
        float sum=0;
        for(auto& s:speakers){
            auto it=gains.find(s.first);
            sum+=s.second->samples.pop()*(it==gains.end()?1.f:it->second);
        }
        pcm[i]=static_cast<int16_t>(std::clamp(sum*gain,-32768.f,32767.f));
    }
}
void capture(ma_device*,void*,const void* in,ma_uint32 n){
    if(!in)return;
    std::lock_guard lock(micLock);
    if(talkOpen)mic.push(static_cast<const int16_t*>(in),n);
}
void testInput(ma_device*,void*,const void* in,ma_uint32 n){
    if(in)monitor->push(static_cast<const int16_t*>(in),n);
}
void testOutput(ma_device*,void* out,const void*,ma_uint32 n){
    auto pcm=static_cast<int16_t*>(out);
    float gain=volume.load();
    std::lock_guard guard(monitor->lock);
    for(unsigned i=0;i<n;++i)
        pcm[i]=int16_t(std::clamp(monitor->ready.pop()*gain,-32768.f,32767.f));
}
void stopMonitor(){
    if(!monitor)return;
    if(recording)ma_device_uninit(&input);
    if(playing)ma_device_uninit(&output);
    recording=playing=false;
    monitor.reset();
    peakLevel=0;
}
int start(ma_device& device,ma_device_type type,ma_device_data_proc proc){
    auto cfg=ma_device_config_init(type);
    cfg.sampleRate=48000;cfg.periodSizeInFrames=480;
    cfg.capture.format=cfg.playback.format=ma_format_s16;
    cfg.capture.channels=cfg.playback.channels=1;
    cfg.dataCallback=proc;
    if(type==ma_device_type_capture && selected[1])cfg.capture.pDeviceID=&chosen[1];
    else if(type==ma_device_type_playback && selected[0])cfg.playback.pDeviceID=&chosen[0];
    int rc=ma_device_init(nullptr,&cfg,&device);
    if(!rc && device.pContext->backend!=ma_backend_wasapi){ma_device_uninit(&device);return MA_NO_BACKEND;}
    if(rc)return rc;
    rc=ma_device_start(&device);
    if(rc)ma_device_uninit(&device);
    return rc;
}
}
API cd_mic(int on){
    std::lock_guard guard(devicesLock);
    stopMonitor();
    noise.reset();
    if(recording){ma_device_uninit(&input);recording=false;}
    {std::lock_guard lock(micLock);mic={};talkOpen=on==1;}
    if(enc){opus_encoder_destroy(enc);enc=nullptr;}
    if(!on)return 0;
    int rc=0;
    hangover=0;
    noise=std::make_unique<Filter>();
    if(!noise->rn)return MA_OUT_OF_MEMORY;
    enc=opus_encoder_create(48000,1,OPUS_APPLICATION_VOIP,&rc);
    if(rc)return rc;
    rc=start(input,ma_device_type_capture,capture);
    recording=!rc;
    return rc;
}
API cd_talk(int on){
    std::lock_guard lock(micLock);
    talkOpen=on!=0;
    mic={};
    hangover=0;
    return 0;
}
API cd_speaker(int on){
    std::lock_guard guard(devicesLock);
    stopMonitor();
    if(playing){ma_device_uninit(&output);playing=false;}
    {std::lock_guard lock(mixLock);speakers.clear();gains.clear();filters.clear();}
    if(!on)return 0;
    int rc=start(output,ma_device_type_playback,play);
    playing=!rc;return rc;
}
API cd_volume(int gain){volume=signalGain(gain);return 0;}
API cd_decode(uint32_t id,const unsigned char* data,int len){
    std::unique_lock lock(mixLock);
    if(!len){speakers.erase(id);gains.erase(id);filters.erase(id);return 0;}
    auto& slot=speakers[id];if(!slot)slot=std::make_shared<Speaker>();
    auto sp=slot;
    auto it=filters.find(id);
    auto filter=it==filters.end()?nullptr:it->second;
    // Each SSRC has one RTP reader. Keep DSP off the playback lock.
    lock.unlock();
    int rc=0;
    if(!sp->decoder)sp->decoder=opus_decoder_create(48000,1,&rc);
    if(rc)return rc;
    int16_t pcm[5760];
    int n=opus_decode(sp->decoder,data,len,pcm,5760,0);
    if(n<0)return n;
    if(filter){
        float block[480];
        for(int i=0;i+480<=n;i+=480){
            std::copy_n(pcm+i,480,block);
            filter->process(block,true,false);
            for(int j=0;j<480;j++)pcm[i+j]=int16_t(std::clamp(block[j],-32768.f,32767.f));
        }
    }
    lock.lock();
    sp->samples.push(pcm,n);
    lock.unlock();
    int peak=0;for(int i=0;i<n;i++)peak=std::max(peak,std::abs(int(pcm[i])));
    return peak;
}
API cd_encode(unsigned char* data,int cap,int n,unsigned char* level){
    int16_t pcm[2880];
    if(n<=0||n>2880||n%480)return OPUS_BAD_ARG;
    {std::lock_guard lock(micLock);
    if(!talkOpen||!enc||mic.count<size_t(n))return 0;
    for(int i=0;i<n;i++)pcm[i]=mic.pop();}
    float block[480];
    const float gain=inputGain.load();
    const bool filter=suppress.load();
    for(int i=0;i<n;i+=480){
        int size=std::min(480,n-i);
        for(int j=0;j<size;j++)block[j]=pcm[i+j];
        bool gate=detectVoice.load();
        if(filter||gate){
            float speech=noise->process(block,filter,gate);
            if(speech>=0.5f)hangover=30;
            else if(hangover>0)--hangover;
            if(gate && !hangover)std::fill_n(block,480,0.f);
        }
        for(int j=0;j<size;j++)pcm[i+j]=int16_t(std::clamp(block[j]*gain,-32768.f,32767.f));
    }
    double power=0;
    for(int i=0;i<n;i++)power+=double(pcm[i])*pcm[i];
    int db=power>0?int(-10*std::log10(power/n/1073741824.0)):127;
    *level=static_cast<unsigned char>(std::clamp(db,0,127)|(db<52?128:0));
    return opus_encode(enc,pcm,n,data,cap);
}

API cd_list_devices(int captureDevice,char* names,int cap){
    std::lock_guard guard(devicesLock);
    ma_context ctx;
    const ma_backend backend=ma_backend_wasapi;
    int rc=ma_context_init(&backend,1,nullptr,&ctx);
    if(rc)return rc;
    ma_device_info *out,*in;
    ma_uint32 n,m;
    rc=ma_context_get_devices(&ctx,&out,&n,&in,&m);
    if(!rc){
        auto list=captureDevice?in:out;
        unsigned count=captureDevice?m:n;
        auto& saved=devices[captureDevice];
        saved.clear();
        if(count>unsigned(cap))rc=MA_OUT_OF_RANGE;
        else for(unsigned i=0;i<count;i++){
            saved.push_back(list[i]);
            strcpy_s(names+512*i,512,list[i].name);
            ++rc;
        }
    }
    ma_context_uninit(&ctx);
    return rc;
}
API cd_select_device(int kind,int index){
    std::lock_guard guard(devicesLock);
    if(index < -1 || index>=int(devices[kind].size()))return MA_INVALID_ARGS;
    if(kind==0)stopEffect();
    auto old=chosen[kind];bool used=selected[kind];
    selected[kind]=index>=0;
    if(index>=0)chosen[kind]=devices[kind][index].id;
    bool& active=kind?recording:playing;
    if(!active)return 0;
    auto& dev=kind?input:output;
    ma_device_uninit(&dev);
    auto callback=monitor?(kind?testInput:testOutput):(kind?capture:play);
    auto restart=[&]{return start(dev,kind?ma_device_type_capture:ma_device_type_playback,callback);};
    int rc=restart();
    if(rc){chosen[kind]=old;selected[kind]=used;active=restart()==0;}
    return rc;
}
API cd_ai_prepare(){
    static std::mutex prepareLock;
    std::lock_guard guard(prepareLock);
    int rc=ai_prepare();
    aiStatus=rc?rc:1;
    return rc;
}
API cd_ai_status(){return aiStatus.load();}
API cd_filter(int enabled,int gain){
    suppress=(enabled&1)!=0;
    detectVoice=(enabled&2)!=0;
    useAI=(enabled&4)!=0;
    inputGain=signalGain(gain);
    return 0;
}
API cd_meter(int on){
    std::lock_guard guard(devicesLock);
    if(on==2)return peakLevel.exchange(0);
    if(!on){stopMonitor();return 0;}
    if(playing||recording)return MA_INVALID_OPERATION;
    monitor=std::make_unique<MicMonitor>();
    if(!monitor->filter.rn){monitor.reset();return MA_OUT_OF_MEMORY;}
    int rc=start(output,ma_device_type_playback,testOutput);
    playing=!rc;
    if(!rc){
        rc=start(input,ma_device_type_capture,testInput);
        recording=!rc;
    }
    if(rc)stopMonitor();
    return rc;
}
API cd_peer_noise(uint32_t id,int on){
    std::shared_ptr<Filter> state;
    if(on){
        state=std::make_shared<Filter>();
        if(!state->rn)return MA_OUT_OF_MEMORY;
    }
    std::lock_guard guard(mixLock);
    if(on)filters[id]=std::move(state);
    else filters.erase(id);
    return 0;
}
API cd_effect(const unsigned char* data,int len,int gain){
    if(!data){
        std::lock_guard guard(devicesLock);
        stopEffect();
        return 0;
    }
    if(len<=0||gain<0||gain>100)return MA_INVALID_ARGS;
    ma_decoder d;
    auto cfg=ma_decoder_config_init(ma_format_s16,1,48000);
    auto rc=ma_decoder_init_memory(data,len,&cfg,&d);
    if(rc!=MA_SUCCESS)return rc;
    std::vector<int16_t> samples(48000*8);
    ma_uint64 count=0;
    rc=ma_decoder_read_pcm_frames(&d,samples.data(),samples.size(),&count);
    ma_decoder_uninit(&d);
    if(rc!=MA_SUCCESS && rc!=MA_AT_END)return rc;
    if(!count)return MA_INVALID_DATA;
    samples.resize(size_t(count));
    const float factor=signalGain(gain);
    for(auto& v:samples)v=static_cast<int16_t>(v*factor);
    std::lock_guard guard(devicesLock);
    if(!effectActive){
        int result=start(effectDevice,ma_device_type_playback,playEffect);
        if(result)return result;
        effectActive=true;
    }
    std::lock_guard lock(effectLock);
    notice.swap(samples);noticePos=0;
    return static_cast<int>((count+47)/48);
}
API cd_peer_gain(uint32_t key,int gain){
    std::lock_guard guard(mixLock);
    gains[key]=signalGain(gain);return 0;
}
