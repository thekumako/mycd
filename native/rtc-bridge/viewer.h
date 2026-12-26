#pragma once
#include <windows.h>
#include <windowsx.h>
#include <algorithm>
#include <string>
#include <vector>

struct ShareViewer {
    enum Mode { normal, compact, full, app };
    HWND host{};
    enum { shutdown=WM_APP+1, syncGain, restoreView, setStatus, setVoice, setAudience, setVideoSize, setPreviewSize, setViewport };
    HWND root{}, canvas{}, bar{}, pausedLabel{};
    bool minimized=false;
    Mode mode=normal, previous=normal;
    WINDOWPLACEMENT placement{sizeof(WINDOWPLACEMENT)};
    RECT pipRect{}, track{}, buttons[10]{};
    std::vector<std::wstring> (*names)()=nullptr;
    std::vector<std::wstring> audience;
    bool listing=false;
    int gain=70, saved=70, hover=-1, status=0, voice=-1;
    bool sliding=false, local=false;
    HRESULT (*drawPreview)(HWND,int&,int&)=nullptr;
    int srcW=0,srcH=0;
    bool presented=false;
    POINT cursor{};
    ULONGLONG moved=0;
    void (*emit)(int,int)=nullptr;

    int px(int n)const{return MulDiv(n,GetDpiForWindow(root),96);}
    int resizeEdge=0;
    RECT dragStart{};
    POINT dragOrigin{};
    int edgeAt(POINT pt)const{
        RECT r{};GetWindowRect(root,&r);
        int border=px(6);
        bool left=pt.x<r.left+border,right=pt.x>=r.right-border;
        if(pt.y<r.top+border)return left?WMSZ_TOPLEFT:right?WMSZ_TOPRIGHT:WMSZ_TOP;
        if(pt.y>=r.bottom-border)return left?WMSZ_BOTTOMLEFT:right?WMSZ_BOTTOMRIGHT:WMSZ_BOTTOM;
        return left?WMSZ_LEFT:right?WMSZ_RIGHT:0;
    }
    RECT fitCompact(RECT r,int edge,const RECT& work)const{
        int rw=srcW>0?srcW:16,rh=srcH>0?srcH:9;
        int maxW=work.right-work.left,maxH=work.bottom-work.top;
        int w=edge==WMSZ_TOP||edge==WMSZ_BOTTOM?MulDiv(std::max(1L,r.bottom-r.top),rw,rh):r.right-r.left;
        w=std::max({w,px(240),MulDiv(px(135),rw,rh)});
        w=std::max(1,std::min({w,maxW,MulDiv(maxH,rw,rh)}));
        int h=std::clamp(MulDiv(w,rh,rw),1,maxH);
        int x=edge==WMSZ_LEFT||edge==WMSZ_TOPLEFT||edge==WMSZ_BOTTOMLEFT?r.right-w:r.left;
        int y=edge==WMSZ_TOP||edge==WMSZ_TOPRIGHT||edge==WMSZ_TOPLEFT?r.bottom-h:r.top;
        x=std::clamp<int>(x,work.left,work.right-w);
        y=std::clamp<int>(y,work.top,work.bottom-h);
        return {x,y,x+w,y+h};
    }
    void resizeCompact(RECT r,int edge){
        MONITORINFO mi{sizeof(mi)};
        if(!GetMonitorInfoW(MonitorFromWindow(root,MONITOR_DEFAULTTONEAREST),&mi))return;
        r=fitCompact(r,edge,mi.rcWork);
        SetWindowPos(root,nullptr,r.left,r.top,r.right-r.left,r.bottom-r.top,SWP_NOZORDER|SWP_NOACTIVATE);
    }
    void videoSize(int w,int h){
        if(w<=0||h<=0||w>32768||h>32768||(srcW==w&&srcH==h))return;
        bool aspectChanged=srcW*h!=srcH*w||!srcW;
        srcW=w;srcH=h;
        if(mode==compact&&aspectChanged&&!IsIconic(root)){
            RECT r{};GetWindowRect(root,&r);
            resizeCompact(r,WMSZ_TOPLEFT);
        }
        layout();
    }
    bool resizeInput(const MSG& m){
        if(mode!=compact||sliding||(m.message!=WM_LBUTTONDOWN&&m.message!=WM_MOUSEMOVE&&m.message!=WM_LBUTTONUP))return false;
        int edge=resizeEdge?resizeEdge:edgeAt(m.pt);
        if(!edge)return false;
        if(m.message==WM_LBUTTONUP){
            if(!resizeEdge)return false;
            resizeEdge=0;ReleaseCapture();return true;
        }
        auto cursorId=edge<=WMSZ_RIGHT?IDC_SIZEWE:edge==WMSZ_TOP||edge==WMSZ_BOTTOM?IDC_SIZENS:
            edge==WMSZ_TOPLEFT||edge==WMSZ_BOTTOMRIGHT?IDC_SIZENWSE:IDC_SIZENESW;
        SetCursor(LoadCursor(nullptr,cursorId));
        if(m.message==WM_LBUTTONDOWN){
            dragOrigin=m.pt;GetWindowRect(root,&dragStart);
            resizeEdge=edge;SetCapture(root);
        }else if(resizeEdge){
            RECT r=dragStart;
            int dx=m.pt.x-dragOrigin.x,dy=m.pt.y-dragOrigin.y;
            if(edge==WMSZ_TOP)r.top+=dy;
            else if(edge==WMSZ_BOTTOM)r.bottom+=dy;
            else if(edge==WMSZ_LEFT||edge==WMSZ_TOPLEFT||edge==WMSZ_BOTTOMLEFT)r.left+=dx;
            else r.right+=dx;
            resizeCompact(r,edge);
        }
        wake();return true;
    }
    void layout(){
        if(!canvas||(!host&&!bar)||IsIconic(root))return;
        RECT r{};GetClientRect(root,&r);
        int height=host?0:px(mode==compact?36:46);
        int w=r.right,h=std::max(1L,r.bottom-(mode==normal?height:0));
        int cw=w,ch=h;
        if(srcW>0&&srcH>0){
            cw=std::min(w,MulDiv(h,srcW,srcH));
            ch=std::min(h,MulDiv(w,srcH,srcW));
        }
        SetWindowPos(canvas,HWND_BOTTOM,(w-cw)/2,(h-ch)/2,cw,ch,SWP_NOACTIVATE);
        if(host)return;
        SetWindowPos(bar,HWND_TOP,0,r.bottom-height,r.right,height,SWP_NOACTIVATE);
        if(pausedLabel&&status==3)
            SetWindowPos(pausedLabel,HWND_TOP,(w-px(168))/2,(h-px(36))/2,px(168),px(36),SWP_NOACTIVATE|SWP_SHOWWINDOW);
        InvalidateRect(bar,nullptr,FALSE);
    }
    void wake(){
        moved=GetTickCount64();
        if(!IsWindowVisible(bar)&&IsWindowVisible(root)&&!IsIconic(root))ShowWindow(bar,SW_SHOWNOACTIVATE);
    }
    RECT appRect()const{
        RECT r{};
        GetClientRect(host,&r);
        r.top=MulDiv(32,GetDpiForWindow(host),96);
        MapWindowPoints(host,nullptr,reinterpret_cast<POINT*>(&r),2);
        return r;
    }
    void backToList(){
        if(!IsWindow(host))return;
        change(normal);
        ShowWindow(root,SW_HIDE);
        if(IsIconic(host))ShowWindowAsync(host,SW_RESTORE);
        SetForegroundWindow(host);
        emit(30,0);
    }
    void change(Mode target){
        if(target==app){
            if(!IsWindow(host))return;
            if(IsIconic(host))ShowWindowAsync(host,SW_RESTORE);
        }
        if(IsIconic(root))ShowWindow(root,SW_RESTORE);
        if(mode==target)return;
        if(resizeEdge){resizeEdge=0;ReleaseCapture();}
        MONITORINFO mi{sizeof(mi)};
        if(!GetMonitorInfoW(MonitorFromWindow(root,MONITOR_DEFAULTTONEAREST),&mi))return;
        if(mode==normal){
            GetWindowPlacement(root,&placement);
            if(!IsWindowVisible(root))placement.showCmd=SW_HIDE;
            if(IsZoomed(root))ShowWindow(root,SW_RESTORE);
        }
        if(mode==compact)GetWindowRect(root,&pipRect);
        if(target==full)previous=mode;
        if(mode==app||target==app)
            SetWindowLongPtrW(root,GWLP_HWNDPARENT,target==app?reinterpret_cast<LONG_PTR>(host):0);
        mode=target;
        LONG_PTR style=GetWindowLongPtrW(root,GWL_STYLE);
        style&=~(WS_OVERLAPPEDWINDOW|WS_POPUP);
        style|=mode==normal?WS_OVERLAPPEDWINDOW:WS_POPUP;
        SetWindowLongPtrW(root,GWL_STYLE,style);
        if(mode==normal){
            SetWindowPos(root,HWND_NOTOPMOST,0,0,0,0,SWP_NOMOVE|SWP_NOSIZE|SWP_FRAMECHANGED);
            SetWindowPlacement(root,&placement);
        }else{
            RECT r=mode==app?appRect():mi.rcMonitor;
            if(mode==compact){
                if(IsRectEmpty(&pipRect)||!MonitorFromRect(&pipRect,MONITOR_DEFAULTTONULL)){
                    int x=mi.rcWork.right-px(18),y=mi.rcWork.bottom-px(18);
                    pipRect={x-px(480),y-px(270),x,y};
                }
                MONITORINFO area{sizeof(area)};
                if(GetMonitorInfoW(MonitorFromRect(&pipRect,MONITOR_DEFAULTTONEAREST),&area))
                    pipRect=fitCompact(pipRect,WMSZ_TOPLEFT,area.rcWork);
                r=pipRect;
            }
            SetWindowPos(root,mode==app?HWND_NOTOPMOST:HWND_TOPMOST,r.left,r.top,r.right-r.left,r.bottom-r.top,SWP_FRAMECHANGED);
        }
        layout();wake();
    }
    void setGain(int n,bool report){
        if(local)return;
        n=std::clamp(n,0,100);
        if(n==gain)return;
        if(gain>0&&!n)saved=gain;
        gain=n;
        InvalidateRect(bar,nullptr,FALSE);
        if(report)emit(22,n);
    }
    void action(int i){
        switch(i){
        case 0:setGain(gain?0:saved,true);break;
        case 1:emit(23,0);break;
        case 2:change(mode==compact?normal:compact);break;
        case 3:change(mode==full?previous:full);break;
        case 4:SendMessageW(root,WM_CLOSE,0,0);break;
        case 5:emit(24,0);break;
        case 6:emit(25,0);break;
        case 8:change(mode==app?normal:app);break;
        case 9:backToList();break;
        case 7:{
            auto menu=CreatePopupMenu();
            if(!menu)break;
            for(auto& name:audience){
                std::wstring text;
                for(auto c:name){if(c==L'&')text+=c;text+=c;}
                AppendMenuW(menu,MF_STRING,GetMenuItemCount(menu)+1,text.c_str());
            }
            POINT pos{buttons[7].left,buttons[7].top};
            ClientToScreen(bar,&pos);
            listing=true;
            TrackPopupMenu(menu,TPM_BOTTOMALIGN|TPM_RETURNCMD|TPM_NONOTIFY,pos.x,pos.y,0,root,nullptr);
            listing=false;
            DestroyMenu(menu);
            wake();
            break;
        }
        }
    }
    void draw(HDC dc){
        RECT r{};GetClientRect(bar,&r);
        auto mem=CreateCompatibleDC(dc);
        auto bmp=CreateCompatibleBitmap(dc,std::max(1L,r.right),std::max(1L,r.bottom));
        auto old=SelectObject(mem,bmp);
        auto font=CreateFontW(-px(13),0,0,0,FW_MEDIUM,0,0,0,DEFAULT_CHARSET,0,0,CLEARTYPE_QUALITY,0,L"Microsoft YaHei UI");
        auto oldFont=SelectObject(mem,font);
        auto pen=SelectObject(mem,GetStockObject(NULL_PEN));
        auto brush=SelectObject(mem,GetStockObject(DC_BRUSH));
        auto box=[&](RECT b,COLORREF color,int radius){
            SetDCBrushColor(mem,color);
            RoundRect(mem,b.left,b.top,b.right,b.bottom,px(radius),px(radius));
        };
        auto label=[&](RECT b,const wchar_t* text,COLORREF color){
            SetTextColor(mem,color);
            DrawTextW(mem,text,-1,&b,DT_SINGLELINE|DT_CENTER|DT_VCENTER|DT_NOPREFIX|DT_END_ELLIPSIS);
        };
        SetBkMode(mem,TRANSPARENT);
        SetDCBrushColor(mem,RGB(31,32,37));
        FillRect(mem,&r,(HBRUSH)GetStockObject(DC_BRUSH));
        bool narrow=r.right<px(580);
        int pad=px(6),width=px(narrow?46:68),mid=r.bottom/2;
        auto white=RGB(235,236,240);
        const wchar_t* names[]={gain?L"静音":L"恢复",L"刷新",mode==compact?L"还原":L"悬浮",mode==full?L"退出":L"全屏",narrow?L"停止":L"停止观看"};
        if(local)names[4]=narrow?L"关闭":L"关闭预览";
        bool minimal=r.right<px(360);
        track={};buttons[0]={};
        buttons[8]=buttons[9]={};
        bool expanded=host&&mode!=compact&&r.right>=px(600);
        int extra=expanded?px(154):0;
        for(int i=local?1:0;i<5;++i){
            int x=i?r.right-pad-width*(5-i)-(i<3?extra:0):pad;
            buttons[i]={x,pad,x+width-px(2),r.bottom-pad};
            if(i==4||i==hover)box(buttons[i],i==4?RGB(182,45,61):RGB(64,66,74),10);
            label(buttons[i],names[i],white);
        }
        if(expanded){
            int x=buttons[2].right+px(2);
            buttons[8]={x,pad,x+px(78),r.bottom-pad};
            buttons[9]={x+px(80),pad,buttons[3].left-px(2),r.bottom-pad};
            if(hover==8||hover==9)box(buttons[hover],RGB(64,66,74),10);
            label(buttons[8],mode==app?L"退出铺满":L"软件内全屏",white);
            label(buttons[9],L"返回列表",white);
        }
        if(local&&!minimal){
            label({pad,0,std::min(buttons[1].left,LONG(px(160))),r.bottom},L"我的共享预览",white);
        }else if(!local&&!minimal){
        int left=buttons[0].right+px(9),right=std::min<int>(left+px(156),buttons[1].left-px(56));
        track={left,0,std::max(left+1,right),r.bottom};
        int x=left+MulDiv(track.right-left,gain,100);
        box({left,mid-px(2),track.right,mid+px(2)},RGB(80,82,91),4);
        if(gain)box({left,mid-px(2),x,mid+px(2)},RGB(243,109,141),4);
        box({x-px(6),mid-px(6),x+px(6),mid+px(6)},white,12);
        label({track.right+px(4),0,track.right+px(54),r.bottom},(std::to_wstring(gain)+L"%").c_str(),white);
        }
        buttons[5]=buttons[6]={};
        if(!minimal&&voice>=0&&buttons[1].left-track.right>px(local?370:250)&&status==2){
            for(int i=5;i<7;++i){
                int x=buttons[1].left-(7-i)*px(94);
                buttons[i]={x,pad,x+px(90),r.bottom-pad};
                if(hover==i)box(buttons[i],RGB(64,66,74),10);
                label(buttons[i],i==5?(voice&1?L"关闭麦克风":L"开启麦克风"):(voice&2?L"恢复收听":L"停止收听"),white);
            }
        }
        buttons[7]={};
        long edge=buttons[5].left?buttons[5].left:buttons[1].left;
        if(!minimal&&!audience.empty()&&status==2&&edge-track.right>px(144)){
            buttons[7]={track.right+px(56),pad,track.right+px(140),r.bottom-pad};
            if(hover==7)box(buttons[7],RGB(64,66,74),10);
            label(buttons[7],(L"观众  "+std::to_wstring(audience.size())).c_str(),white);
        }
        if(!minimal&&!local&&buttons[1].left-track.right>px(160)&&status!=2)
            label({track.right+px(55),0,buttons[1].left,r.bottom},status==3?L"对方暂停共享":status==1?L"等待画面":L"正在连接",RGB(187,191,203));
        BitBlt(dc,0,0,r.right,r.bottom,mem,0,0,SRCCOPY);
        SelectObject(mem,old);SelectObject(mem,oldFont);SelectObject(mem,pen);SelectObject(mem,brush);
        DeleteObject(font);DeleteObject(bmp);DeleteDC(mem);

    }
    int hit(POINT p)const{
        for(int i=0;i<10;i++)if(PtInRect(&buttons[i],p))return i;
        return -1;
    }
    void slide(int x){setGain(MulDiv(x-track.left,100,track.right-track.left),true);}
    LRESULT handle(HWND h,UINT msg,WPARAM w,LPARAM l){
        if(host){
            switch(msg){
            case setStatus:case syncGain:case setVoice:case setAudience:case restoreView:return 0;
            case WM_TIMER:
                if(w==1){
                    bool hidden=!IsWindowVisible(root)||IsIconic(host);
                    if(minimized!=hidden){minimized=hidden;emit(21,hidden);}
                    return 0;
                }
                if(IsIconic(host))return 0;
                break;
            case WM_SIZE:layout();return 0;
            case WM_GETMINMAXINFO:case WM_DPICHANGED:return DefWindowProcW(h,msg,w,l);
            case WM_DESTROY:
                if(drawPreview)drawPreview(nullptr,srcW,srcH);
                PostQuitMessage(0);return 0;
            }
        }
        if(h==bar){
            POINT p{GET_X_LPARAM(l),GET_Y_LPARAM(l)};
            switch(msg){
            case WM_PAINT:{
                PAINTSTRUCT ps{};
                auto dc=BeginPaint(bar,&ps);
                draw(dc);
                EndPaint(bar,&ps);
                return 0;
            }
            case WM_PRINTCLIENT:draw((HDC)w);return 0;
            case WM_ERASEBKGND:return 1;
            case WM_LBUTTONDOWN:
                if(PtInRect(&track,p)){sliding=true;SetCapture(bar);slide(p.x);}
                else action(hit(p));
                return 0;
            case WM_MOUSEMOVE:
                if(sliding)slide(p.x);
                if(hover!=hit(p)){hover=hit(p);InvalidateRect(bar,nullptr,FALSE);}
                return 0;
            case WM_LBUTTONUP:if(sliding){slide(p.x);ReleaseCapture();}return 0;
            case WM_CAPTURECHANGED:sliding=false;return 0;
            }
            return DefWindowProcW(h,msg,w,l);
        }
        switch(msg){
        case setViewport:{
            if(!host)return 0;
            int width=LOWORD(l),height=HIWORD(l);
            if(!width||!height)ShowWindow(root,SW_HIDE);
            else SetWindowPos(root,HWND_TOP,GET_X_LPARAM(w),GET_Y_LPARAM(w),width,height,SWP_NOACTIVATE|SWP_SHOWWINDOW);
            return 0;
        }
        case shutdown:
            if(listing)EndMenu();
            if(!host&&drawPreview)drawPreview(nullptr,srcW,srcH);
            DestroyWindow(h);return 0;
        case setVideoSize:if(!local)videoSize(int(w),int(l));return 0;
        case setPreviewSize:if(local)videoSize(int(w),int(l));return 0;
        case WM_CAPTURECHANGED:resizeEdge=0;return 0;
        case syncGain:if(!sliding)setGain(int(w),false);return 0;
        case setAudience:audience=names();InvalidateRect(bar,nullptr,FALSE);return 0;
        case setVoice:voice=int(w);InvalidateRect(bar,nullptr,FALSE);return 0;
        case setStatus:
            status=int(w);
            if(status==3)layout();else ShowWindow(pausedLabel,SW_HIDE);
            InvalidateRect(bar,nullptr,FALSE);return 0;
        case WM_CTLCOLORSTATIC:
            if((HWND)l==pausedLabel){
                SetBkColor((HDC)w,RGB(31,32,37));SetTextColor((HDC)w,RGB(235,236,240));
                SetDCBrushColor((HDC)w,RGB(31,32,37));return (LRESULT)GetStockObject(DC_BRUSH);
            }
            break;
        case restoreView:
            if(IsIconic(root))ShowWindow(root,SW_RESTORE);
            if(!IsWindowVisible(root))ShowWindow(root,SW_SHOW);
            SetForegroundWindow(root);wake();return 0;
        case WM_CLOSE:ShowWindow(h,SW_HIDE);emit(6,0);return 0;
        case WM_DESTROY:PostQuitMessage(0);return 0;
        case WM_GETMINMAXINFO:
            if(root&&mode==normal)reinterpret_cast<MINMAXINFO*>(l)->ptMinTrackSize={px(410),px(250)};
            return 0;
        case WM_SIZE:
            if(canvas){
                layout();
                if(minimized!=(w==SIZE_MINIMIZED)){minimized=w==SIZE_MINIMIZED;emit(21,minimized);}
            }
            return 0;
        case WM_DPICHANGED:{
            auto r=reinterpret_cast<RECT*>(l);
            SetWindowPos(h,nullptr,r->left,r->top,r->right-r->left,r->bottom-r->top,SWP_NOZORDER|SWP_NOACTIVATE);
            layout();return 0;
        }
        case WM_TIMER:{
            if(IsIconic(root)||!IsWindowVisible(root))return 0;
            if(mode==app&&w==1&&!IsIconic(host)){
                RECT r=appRect(),current{};
                GetWindowRect(root,&current);
                if(!EqualRect(&current,&r))
                    SetWindowPos(root,nullptr,r.left,r.top,r.right-r.left,r.bottom-r.top,SWP_NOZORDER|SWP_NOACTIVATE);
            }
            if(w==2&&drawPreview){
                int width=0,height=0;
                HRESULT rc=drawPreview(canvas,width,height);
                if(FAILED(rc)){KillTimer(root,2);emit(27,rc);}
                else {
                    videoSize(width,height);
                    if(rc==S_OK&&!presented){presented=true;emit(28,0);}
                }
                return 0;
            }
            POINT p{};GetCursorPos(&p);
            RECT area{};GetWindowRect(bar,&area);
            bool over=PtInRect(&area,p);
            if(!over&&hover!=-1){hover=-1;InvalidateRect(bar,nullptr,FALSE);}
            if(mode==normal)return 0;
            RECT bounds{};GetWindowRect(root,&bounds);
            if(listing||sliding||(PtInRect(&bounds,p)&&(over||cursor.x!=p.x||cursor.y!=p.y)))wake();
            cursor=p;
            if(GetTickCount64()-moved>2300&&IsWindowVisible(bar))ShowWindow(bar,SW_HIDE);
            return 0;
        }
        }
        return DefWindowProcW(h,msg,w,l);
    }
    static LRESULT CALLBACK procedure(HWND h,UINT msg,WPARAM w,LPARAM l){
        auto self=reinterpret_cast<ShareViewer*>(GetWindowLongPtrW(h,GWLP_USERDATA));
        if(msg==WM_NCCREATE){
            self=static_cast<ShareViewer*>(reinterpret_cast<CREATESTRUCTW*>(l)->lpCreateParams);
            SetWindowLongPtrW(h,GWLP_USERDATA,reinterpret_cast<LONG_PTR>(self));
            if(!self->root)self->root=h;else self->bar=h;
        }
        return self?self->handle(h,msg,w,l):DefWindowProcW(h,msg,w,l);
    }
    bool create(const wchar_t* title){
        WNDCLASSW cls{};
        cls.hInstance=GetModuleHandleW(nullptr);cls.lpfnWndProc=procedure;cls.lpszClassName=L"CdappNativeViewer";
        cls.hCursor=LoadCursor(nullptr,IDC_ARROW);cls.hbrBackground=(HBRUSH)GetStockObject(BLACK_BRUSH);
        if(!RegisterClassW(&cls)&&GetLastError()!=ERROR_CLASS_ALREADY_EXISTS)return false;
        if(host){
            if(!CreateWindowExW(WS_EX_NOPARENTNOTIFY,cls.lpszClassName,nullptr,WS_CHILD|WS_CLIPCHILDREN|WS_CLIPSIBLINGS,
                                0,0,1,1,host,nullptr,cls.hInstance,this))return false;
        }else if(!CreateWindowW(cls.lpszClassName,title,WS_OVERLAPPEDWINDOW|WS_CLIPCHILDREN,
                         CW_USEDEFAULT,CW_USEDEFAULT,1024,650,nullptr,nullptr,cls.hInstance,this))return false;
        cls.style=CS_DBLCLKS;
        cls.lpfnWndProc=DefWindowProcW;
        cls.lpszClassName=L"CdappVideoCanvas";
        if(!RegisterClassW(&cls)&&GetLastError()!=ERROR_CLASS_ALREADY_EXISTS){DestroyWindow(root);return false;}
        canvas=CreateWindowW(cls.lpszClassName,nullptr,WS_CHILD|WS_VISIBLE|WS_CLIPSIBLINGS,0,0,1,1,root,nullptr,cls.hInstance,nullptr);
        if(host){
            if(!canvas){DestroyWindow(root);return false;}
            SetTimer(root,1,200,nullptr);
            return true;
        }
        if(!canvas||!CreateWindowW(L"CdappNativeViewer",nullptr,WS_CHILD|WS_VISIBLE|WS_CLIPSIBLINGS,
                                 0,0,1,1,root,nullptr,cls.hInstance,this)){
            DestroyWindow(root);return false;
        }
        pausedLabel=CreateWindowW(L"STATIC",L"屏幕共享已暂停",WS_CHILD|SS_CENTER|SS_CENTERIMAGE|WS_CLIPSIBLINGS,
            0,0,1,1,root,nullptr,cls.hInstance,nullptr);
        if(!pausedLabel){DestroyWindow(root);return false;}
        SendMessageW(pausedLabel,WM_SETFONT,(WPARAM)GetStockObject(DEFAULT_GUI_FONT),FALSE);
        layout();SetTimer(root,1,120,nullptr);return true;
    }
    bool input(const MSG& m){
        if(m.hwnd!=root&&!IsChild(root,m.hwnd))return false;
        if(host){
            if(m.message==WM_LBUTTONDBLCLK){emit(31,0);return true;}
            if(m.message==WM_KEYDOWN&&(m.wParam==VK_ESCAPE||m.wParam==VK_F11)){
                PostMessageW(host,m.message,m.wParam,m.lParam);return true;
            }
            return false;
        }
        if(resizeInput(m))return true;
        if(m.message==WM_KEYDOWN){
            if(m.lParam&(1LL<<30))return false;
            switch(m.wParam){
            case VK_ESCAPE:if(mode!=normal)change(mode==full?previous:normal);break;
            case VK_F11:action(3);break;
            case VK_BACK:backToList();break;
            case 'F':action(8);break;
            case VK_F5:action(1);break;
            case 'M':action(0);break;
            case 'P':action(2);break;
            case VK_UP:setGain(gain+5,true);break;
            case VK_DOWN:setGain(gain-5,true);break;
            default:return false;
            }
            wake();return true;
        }
        if(m.message==WM_MOUSEWHEEL){
            if(local||(GET_KEYSTATE_WPARAM(m.wParam)&MK_CONTROL))return false;
            int delta=GET_WHEEL_DELTA_WPARAM(m.wParam);
            if(!delta)return false;
            setGain(delta>0?(gain/5+1)*5:((gain+4)/5-1)*5,true);wake();return true;
        }
        if(m.hwnd!=bar){
            if(m.message==WM_LBUTTONDBLCLK){action(3);return true;}
            if(m.message==WM_LBUTTONDOWN&&mode==compact){
                ReleaseCapture();SendMessageW(root,WM_NCLBUTTONDOWN,HTCAPTION,MAKELPARAM(m.pt.x,m.pt.y));return true;
            }
        }
        return false;
    }
};

