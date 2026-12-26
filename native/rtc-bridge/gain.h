#pragma once
#include <cmath>

inline float signalGain(int percent) {
    if(percent==0 || percent==100 || percent==200)return percent*.01f;
    if(percent>100)return std::exp2((percent-100)*.01f);
    return std::expm1(2.302585093f*percent*.01f)/9.f;
}

inline int sdkGain(int percent) {
    const int gain=int(std::lround(signalGain(percent)*100.f));
    return percent>0 && !gain ? 1 : gain;
}
