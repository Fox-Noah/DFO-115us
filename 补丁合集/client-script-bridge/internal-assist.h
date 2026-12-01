#pragma once
#pragma comment(lib, "user32.lib")
#pragma comment(lib, "gdi32.lib")
// Home 呼出的本机内辅：只放大本地玩家 STR/INT getter 的返回值。
//
// 设计边界（不要越界扩展）：
//   1. 伤害在客户端本地计算，服务端没有可用倍率出口；本模块只改本地玩家属性读取。
//   2. STR/INT 是伤害链里的 S53/S57，VIT/SPR 不改，避免把血防和生存一起放大。
//   3. 通过 0x145EFAFB0() 取本地玩家，stats 指针 = 本地玩家 + 0x2368；
//      其他玩家、APC、宠物、怪物和面板查询全部原样返回。
//   4. 不写磁盘 EXE，不持久化到游戏目录以外的任何位置；倍率存 lua115/internal-assist.ini。
//
// 地址绑定：当前 115US DFO.exe（246,480,896 B，TimeDateStamp 0x6a969118）。
// 任一守卫字节不符就整个模块不安装，不影响既有桥接补丁。

static const unsigned long long kAssistStrGetterRva = 0x7222170ULL;   // VA 0x147222170
static const unsigned long long kAssistIntGetterRva = 0x72216d0ULL;   // VA 0x1472216D0
static const unsigned long long kAssistLocalPlayerRva = 0x5efafb0ULL; // VA 0x145EFAFB0
static const unsigned long long kAssistStatsOffset = 0x2368ULL;

using AssistStatGetter = int(__fastcall*)(void* stats);
using AssistLocalPlayer = void* (__fastcall*)();

static std::atomic<float> assistMultiplier{5.0f};
static AssistStatGetter originalAssistStr = nullptr, originalAssistInt = nullptr;
static AssistLocalPlayer assistLocalPlayer = nullptr;
static void* assistStrTarget = nullptr, * assistIntTarget = nullptr;
static thread_local bool inAssistGetter = false;

static HWND assistWindow = nullptr;
static HANDLE assistUiThread = nullptr;
static DWORD assistUiThreadId = 0;
static std::atomic<bool> assistStopping{false};
static bool assistHomeHeld = false;

static std::wstring assistIniPath() {
    return root + L"\\lua115\\internal-assist.ini";
}

static void assistRoundMultiplier(double& value) {
    if (!std::isfinite(value)) value = 5.0;
    if (value < 1.0) value = 1.0;
    if (value > 20.0) value = 20.0;
    value = std::floor(value * 2.0 + 0.5) / 2.0; // 0.5 一档
}

static void assistLoadMultiplier() {
    wchar_t buffer[64] = L"5.0";
    GetPrivateProfileStringW(L"assist", L"multiplier", L"5.0", buffer, 64, assistIniPath().c_str());
    double value = _wtof(buffer);
    assistRoundMultiplier(value);
    assistMultiplier.store(static_cast<float>(value));
}

static void assistSaveMultiplier() {
    wchar_t buffer[32];
    std::swprintf(buffer, 32, L"%.1f", static_cast<double>(assistMultiplier.load()));
    WritePrivateProfileStringW(L"assist", L"multiplier", buffer, assistIniPath().c_str());
    char line[128];
    std::snprintf(line, sizeof(line), "internal_assist=multiplier_saved value=%.1f", assistMultiplier.load());
    logLine(line);
}

struct AssistGetterGuard {
    bool previous;
    AssistGetterGuard() : previous(inAssistGetter) { inAssistGetter = true; }
    ~AssistGetterGuard() { inAssistGetter = previous; }
};

static int assistScaleGetter(AssistStatGetter original, void* stats) {
    if (!original) return 0;
    AssistGetterGuard guard;
    const int value = original(stats);
    if (!stats || !assistLocalPlayer || value <= 0) return value;
    void* local = assistLocalPlayer();
    if (!local) return value;
    // four-attribute container starts at actor+0x2368 (STR +0x98 => actor+0x2400).
    if (reinterpret_cast<uintptr_t>(stats) != reinterpret_cast<uintptr_t>(local) + kAssistStatsOffset)
        return value;
    double scaled = static_cast<double>(value) * static_cast<double>(assistMultiplier.load());
    if (scaled > 2147483647.0) scaled = 2147483647.0;
    return static_cast<int>(scaled);
}

static int __fastcall assistHookedStr(void* stats) { return assistScaleGetter(originalAssistStr, stats); }
static int __fastcall assistHookedInt(void* stats) { return assistScaleGetter(originalAssistInt, stats); }

static void assistPaint(HWND hwnd) {
    PAINTSTRUCT ps;
    HDC hdc = BeginPaint(hwnd, &ps);
    RECT client{};
    GetClientRect(hwnd, &client);

    HBRUSH background = CreateSolidBrush(RGB(32, 34, 38));
    FillRect(hdc, &client, background);
    DeleteObject(background);

    HFONT font = static_cast<HFONT>(GetStockObject(DEFAULT_GUI_FONT));
    HGDIOBJ previousFont = SelectObject(hdc, font);
    SetBkMode(hdc, TRANSPARENT);
    SetTextColor(hdc, RGB(235, 238, 242));

    wchar_t line[96];
    std::swprintf(line, 96, L"内辅总倍率  %.1fx   (Home 隐藏 / 拖动调节)", assistMultiplier.load());
    RECT text{12, 10, client.right - 12, 32};
    DrawTextW(hdc, line, -1, &text, DT_LEFT | DT_SINGLELINE | DT_VCENTER);

    const int left = 14, right = client.right - 16, top = 44, bottom = 60;
    RECT bar{left, top, right, bottom};
    HBRUSH track = CreateSolidBrush(RGB(78, 82, 90));
    FillRect(hdc, &bar, track);
    DeleteObject(track);
    const double ratio = (static_cast<double>(assistMultiplier.load()) - 1.0) / 19.0;
    RECT fill{left, top, left + static_cast<int>((right - left) * ratio), bottom};
    HBRUSH active = CreateSolidBrush(RGB(90, 170, 255));
    FillRect(hdc, &fill, active);
    DeleteObject(active);

    SetTextColor(hdc, RGB(176, 182, 190));
    RECT hints{14, 64, client.right - 14, 82};
    DrawTextW(hdc, L"1x                                         20x", -1, &hints, DT_LEFT | DT_SINGLELINE | DT_VCENTER);

    SelectObject(hdc, previousFont);
    EndPaint(hwnd, &ps);
}

static void assistSetFromPointer(HWND hwnd, int x) {
    RECT client{};
    GetClientRect(hwnd, &client);
    const int left = 14, right = client.right - 16;
    if (right <= left) return;
    double ratio = static_cast<double>(x - left) / static_cast<double>(right - left);
    if (ratio < 0.0) ratio = 0.0;
    if (ratio > 1.0) ratio = 1.0;
    double value = 1.0 + ratio * 19.0;
    assistRoundMultiplier(value);
    assistMultiplier.store(static_cast<float>(value));
    InvalidateRect(hwnd, nullptr, FALSE);
}

static LRESULT CALLBACK assistWndProc(HWND hwnd, UINT message, WPARAM wParam, LPARAM lParam) {
    switch (message) {
    case WM_PAINT:
        assistPaint(hwnd);
        return 0;
    case WM_LBUTTONDOWN:
        SetCapture(hwnd);
        assistSetFromPointer(hwnd, static_cast<int>(static_cast<short>(LOWORD(lParam))));
        return 0;
    case WM_MOUSEMOVE:
        if (wParam & MK_LBUTTON)
            assistSetFromPointer(hwnd, static_cast<int>(static_cast<short>(LOWORD(lParam))));
        return 0;
    case WM_LBUTTONUP:
        if (GetCapture() == hwnd) ReleaseCapture();
        assistSaveMultiplier();
        return 0;
    case WM_TIMER:
        if (wParam == 1) {
            const bool down = (GetAsyncKeyState(VK_HOME) & 0x8000) != 0;
            if (IsWindowVisible(hwnd))
                SetWindowPos(hwnd, HWND_TOPMOST, 0, 0, 0, 0,
                             SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_SHOWWINDOW);
            if (down && !assistHomeHeld) {
                if (IsWindowVisible(hwnd)) {
                    ShowWindow(hwnd, SW_HIDE);
                    logLine("internal_assist=home_toggled visible=0");
                } else {
                    ShowWindow(hwnd, SW_SHOW);
                    SetWindowPos(hwnd, HWND_TOPMOST, 0, 0, 0, 0,
                                 SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_SHOWWINDOW);
                    InvalidateRect(hwnd, nullptr, FALSE);
                    logLine("internal_assist=home_toggled visible=1");
                }
            }
            assistHomeHeld = down;
        }
        return 0;
    case WM_CLOSE:
        ShowWindow(hwnd, SW_HIDE);
        return 0;
    case WM_DESTROY:
        PostQuitMessage(0);
        return 0;
    default:
        return DefWindowProcW(hwnd, message, wParam, lParam);
    }
}

static DWORD WINAPI assistUiThreadProc(LPVOID) {
    WNDCLASSW wc{};
    wc.lpfnWndProc = assistWndProc;
    wc.hInstance = module;
    wc.hCursor = LoadCursorW(nullptr, reinterpret_cast<LPCWSTR>(IDC_ARROW));
    wc.hbrBackground = reinterpret_cast<HBRUSH>(COLOR_WINDOW + 1);
    wc.lpszClassName = L"DNFLuaInternalAssist";
    if (!RegisterClassW(&wc) && GetLastError() != ERROR_CLASS_ALREADY_EXISTS) {
        logLine("internal_assist=window_class_failed");
        return 1;
    }
    assistWindow = CreateWindowExW(WS_EX_TOPMOST | WS_EX_LAYERED | WS_EX_TOOLWINDOW,
                                   L"DNFLuaInternalAssist", L"内辅 · 总倍率",
                                   WS_POPUP | WS_CAPTION | WS_SYSMENU,
                                   24, 120, 340, 104,
                                   nullptr, nullptr, module, nullptr);
    if (!assistWindow) {
        logLine("internal_assist=window_create_failed");
        return 1;
    }
    SetLayeredWindowAttributes(assistWindow, 0, 230, LWA_ALPHA);
    ShowWindow(assistWindow, SW_HIDE);
    SetTimer(assistWindow, 1, 30, nullptr);
    char line[160];
    std::snprintf(line, sizeof(line), "internal_assist=ui_created hwnd=%p multiplier=%.1f",
                  static_cast<void*>(assistWindow), assistMultiplier.load());
    logLine(line);

    MSG message{};
    while (!assistStopping.load() && GetMessageW(&message, nullptr, 0, 0) > 0) {
        TranslateMessage(&message);
        DispatchMessageW(&message);
    }
    if (assistWindow) {
        DestroyWindow(assistWindow);
        assistWindow = nullptr;
    }
    return 0;
}

static void installInternalAssistGetters(unsigned char* image) {
    static const unsigned char getterPrologue[] = {
        0x48, 0x89, 0x5c, 0x24, 0x18, 0x48, 0x89, 0x74, 0x24, 0x20, 0x57, 0x48, 0x83, 0xec, 0x20
    };
    static const unsigned char localPrologue[] = {
        0x48, 0x8b, 0x0d, 0xd1, 0x1a, 0x03, 0x09, 0x45, 0x33, 0xc9
    };
    unsigned char* strSite = image + kAssistStrGetterRva;
    unsigned char* intSite = image + kAssistIntGetterRva;
    unsigned char* localSite = image + kAssistLocalPlayerRva;
    if (std::memcmp(strSite, getterPrologue, sizeof(getterPrologue)) ||
        std::memcmp(intSite, getterPrologue, sizeof(getterPrologue)) ||
        std::memcmp(localSite, localPrologue, sizeof(localPrologue))) {
        // gbf-damagefont already owns these two getters in the production load
        // chain. It applies the same ini multiplier in StrengthWithSpirit /
        // IntelligenceWithSpirit. The Home panel must still work in that case.
        logLine("internal_assist=getter_hooks_skipped_damagefont_owns");
        return;
    }
    assistLocalPlayer = reinterpret_cast<AssistLocalPlayer>(localSite);
    if (MH_CreateHook(strSite, reinterpret_cast<void*>(&assistHookedStr),
                      reinterpret_cast<void**>(&originalAssistStr)) != MH_OK ||
        MH_CreateHook(intSite, reinterpret_cast<void*>(&assistHookedInt),
                      reinterpret_cast<void**>(&originalAssistInt)) != MH_OK) {
        logLine("internal_assist=hook_create_failed panel_still_active");
        return;
    }
    if (MH_QueueEnableHook(strSite) != MH_OK ||
        MH_QueueEnableHook(intSite) != MH_OK ||
        MH_ApplyQueued() != MH_OK) {
        logLine("internal_assist=hook_enable_failed panel_still_active");
        MH_RemoveHook(strSite);
        MH_RemoveHook(intSite);
        return;
    }
    assistStrTarget = strSite;
    assistIntTarget = intSite;
    char line[192];
    std::snprintf(line, sizeof(line),
                  "internal_assist=getter_hooks_installed str=0x%llx int=0x%llx local=0x%llx",
                  kAssistStrGetterRva, kAssistIntGetterRva, kAssistLocalPlayerRva);
    logLine(line);
}

// 倍功内辅已移除：不再创建 Home 浮层，也不再安装 STR/INT 放大 hook。
// 保留空实现以维持 bridge.cpp 的调用点，避免影响其余桥接补丁。
static bool installInternalAssist(unsigned char*) {
    logLine("internal_assist=removed_by_configuration");
    return false;
}

static void removeInternalAssist() {
}
