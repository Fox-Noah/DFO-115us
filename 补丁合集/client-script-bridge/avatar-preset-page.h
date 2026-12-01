#pragma once
// 装扮预设多页修正：让改名(CMD1585)、保存(CMD2064)、穿戴(CMD1586)都携带玩家实际点选的页号。
//
// 背景（115US DFO.exe 2.38.2.34, TimeDateStamp 0x6a969118, ImageBase 0x140000000）：
//   三个 sender 都调用同一个 0x1410bf980(control, index) 取页对象，然后从页对象
//   首字节读页号。实机该字节恒为 1（bridge.log: index=0/1/2/3/9 时 raw 全 =1），
//   导致 1~10 页的操作全部落到预设1；改名 ACK handler 也用它匹配页对象，匹配
//   失败就不会写新名字 —— 这正是「改名要切页再切回才显示」的原因。
//   真正随点选变化的是 [control+0x730] 的 0 起下标，页号 = index+1。
//
// ★★ 2026-12-01 崩溃回归：旧版在 .text 做 inline jmp 到自建 VirtualAlloc cave，
//   点击「穿戴预设」时 RIP = 自建 cave 基址、access=8（执行权限违例）—— 反外挂
//   把自建可执行页的执行位清掉了。本版取消全部 inline patch 与自建 cave，
//   只用已长期稳定运行的 MinHook 函数级 hook。
//
// 修复点：
//   1. hook 0x1410bf980（共用取页函数）：返回前把页对象首字节持久写成 index+1。
//      三个 sender 与改名 ACK handler 从此都读到正确页号，无需逐个 hook sender。
//   2. hook 0x14345f530（改名 sender）：[window+0x5e8] 同样临时写真实页号。
//      （该字段不走页对象，必须单独处理。）
//   3. 在取页 hook 里把 noti1585 记录里的来源容器/槽号同步进 12 个预设槽位对象。
//      客户端 0x1410c5630 重建预设页时会清空槽位对象的 +0x40/+0x41，
//      之后再点保存（CMD2064）就只有本次新增的那一格有来源 —— "在预设2
//      已有头部/帽子的情况下加脸部，保存后只剩脸部"。反过来，穿戴预设1后
//      切到预设2，槽位对象又会残留预设1的来源（kind=0 + Worn 槽号），
//      保存时把预设1的装扮写进预设2。所以只要预览模板与页记录模板一致，
//      就强制写回当前页记录的来源（不只是"来源已清空"时才回填）；用户
//      新增/替换/删除的槽模板与记录不一致，不会被覆盖。
//
// 设计边界（不要越界扩展）：
//   1. 只读客户端数据，不改磁盘 EXE，不持久化任何东西，不再改动 .text 指令。
//   2. 页号越界（index 不在 0..9）一律不动，绝不崩溃。
//   3. 地址先做映像基址换算与字节守卫；版本不符整个模块不安装，不影响既有桥接补丁。

#include <atomic>
#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <cstring>

// 全部以 DFO.exe 映像基址为基准；守卫通过后才会使用。
static const unsigned long long kAppPresetGlobalWindowRva = 0x0e683c78ULL; // VA 0x14e683c78
static const unsigned long long kAppPresetGetControlRva    = 0x0667bb90ULL; // VA 0x14667bb90
static const unsigned long long kAppPresetGetPageRva       = 0x10bf980ULL;  // VA 0x1410bf980
static const unsigned long long kAppPresetControlId        = 0x81aULL;
static const unsigned long long kAppPresetPageIndexOffset  = 0x730ULL;
static const unsigned long long kAppPresetRenameRva        = 0x0345f530ULL;
static const unsigned long long kAppPresetRenamePageOff    = 0x5e8ULL;
static const unsigned long long kAppPresetSlotArrayOff     = 0x748ULL; // 12 个槽位对象指针，步长 0x10
static const unsigned long long kAppPresetSlotCount        = 12ULL;
static const unsigned long long kAppPresetItemTemplateOff  = 0x358ULL; // 槽位 +0x10 指向的物品对象

using AppPresetRenameFn = bool(__fastcall*)(void* window);
using AppPresetGetControlFn = void*(__fastcall*)(void*, int, int);
using AppPresetGetPageFn = void*(__fastcall*)(void*, int);

static void* appPresetGlobalSlot = nullptr;
static void* appPresetGetControlFn = nullptr;
static void* appPresetGetPageTarget = nullptr;
static AppPresetGetPageFn appPresetOriginalGetPage = nullptr;
static void* appPresetRenameTarget = nullptr;
static AppPresetRenameFn appPresetOriginalRename = nullptr;
static std::atomic<bool> appPresetActive{false};

static void removeAvatarPresetPage();

static bool appPresetReadable(const void* address, std::size_t size) {
    if (!address || !size) return false;
    MEMORY_BASIC_INFORMATION info{};
    return VirtualQuery(address, &info, sizeof(info)) && info.State == MEM_COMMIT &&
        !(info.Protect & (PAGE_NOACCESS | PAGE_GUARD)) &&
        reinterpret_cast<std::uintptr_t>(address) + size <=
        reinterpret_cast<std::uintptr_t>(info.BaseAddress) + info.RegionSize;
}

// 写入前必须确认可写，避免任何只读页触发新的 access violation。
static bool appPresetWritable(const void* address, std::size_t size) {
    if (!address || !size) return false;
    MEMORY_BASIC_INFORMATION info{};
    return VirtualQuery(address, &info, sizeof(info)) && info.State == MEM_COMMIT &&
        (info.Protect == PAGE_READWRITE || info.Protect == PAGE_EXECUTE_READWRITE) &&
        reinterpret_cast<std::uintptr_t>(address) + size <=
        reinterpret_cast<std::uintptr_t>(info.BaseAddress) + info.RegionSize;
}

// 从全局窗口控件取 0 起页下标；失败返回 -1。
static int appPresetCurrentIndex() {
    if (!appPresetGlobalSlot || !appPresetGetControlFn) return -1;
    if (!appPresetReadable(appPresetGlobalSlot, sizeof(void*))) return -1;
    void* window = *reinterpret_cast<void**>(appPresetGlobalSlot);
    if (!window || !appPresetReadable(window, 0x8)) return -1;
    auto getControl = reinterpret_cast<AppPresetGetControlFn>(appPresetGetControlFn);
    void* control = getControl(window, static_cast<int>(kAppPresetControlId), 0);
    if (!control || !appPresetReadable(reinterpret_cast<char*>(control) + kAppPresetPageIndexOffset, 4)) return -1;
    std::int32_t index = *reinterpret_cast<std::int32_t*>(
        reinterpret_cast<char*>(control) + kAppPresetPageIndexOffset);
    return (index >= 0 && index <= 9) ? static_cast<int>(index) : -1;
}

// 预设页里的记录是 0x58 字节树节点：+0/+8 是左右孩子，+0x10 是父节点，
// +0x18/+0x19 是树标记（标记非 0 = 哨兵），+0x1c = 槽序号，+0x20 = 模板号，
// +0x40..+0x48 = 来源容器/槽号（服务端 noti1585 已回填）。
// 把记录里的来源还原到窗口的 12 个槽位对象，必须在 CMD2064 sender 读它们之前。
static void appPresetRestorePresetNode(void* window, const void* node,
                                       void** visited, int& visitedCount, int depth) {
    if (!node || depth > 32 || visitedCount >= 64) return;
    if (!appPresetReadable(node, 0x58)) return;
    const unsigned char* record = reinterpret_cast<const unsigned char*>(node);
    if (record[0x19] != 0) return; // 哨兵节点
    for (int i = 0; i < visitedCount; ++i) {
        if (visited[i] == node) return;
    }
    visited[visitedCount++] = const_cast<void*>(node);

    appPresetRestorePresetNode(window, *reinterpret_cast<void* const*>(record + 0x00), visited, visitedCount, depth + 1);
    appPresetRestorePresetNode(window, *reinterpret_cast<void* const*>(record + 0x08), visited, visitedCount, depth + 1);

    std::int32_t slotIndex = *reinterpret_cast<const std::int32_t*>(record + 0x1c);
    std::int32_t templateId = *reinterpret_cast<const std::int32_t*>(record + 0x20);
    if (slotIndex < 0 || slotIndex >= static_cast<std::int32_t>(kAppPresetSlotCount) || templateId <= 0) return;

    const std::size_t slotArraySize = static_cast<std::size_t>(kAppPresetSlotCount) * 0x10;
    if (!window || !appPresetReadable(reinterpret_cast<const char*>(window) + kAppPresetSlotArrayOff, slotArraySize)) return;
    unsigned char* slot = *reinterpret_cast<unsigned char**>(
        reinterpret_cast<char*>(window) + kAppPresetSlotArrayOff + static_cast<std::size_t>(slotIndex) * 0x10);
    if (!slot || !appPresetReadable(slot, 0x52) || !appPresetWritable(slot + 0x40, 9)) return;

    // 0x14501c1f0 把物品模板写进物品对象 +0x358；槽位 +0x10 指向该物品。
    // 模板对不上说明这是玩家刚加的新件（记录里还没有）或刚删的旧件（模板=-1），
    // 两种情况都不能用页里的旧来源覆盖。
    void* item = *reinterpret_cast<void**>(slot + 0x10);
    if (!item || !appPresetReadable(reinterpret_cast<const char*>(item) + kAppPresetItemTemplateOff, 4)) return;
    if (*reinterpret_cast<std::int32_t*>(reinterpret_cast<char*>(item) + kAppPresetItemTemplateOff) != templateId) return;

    // ★ 预览模板与当前页记录一致时，必须**强制**写回当前页来源，不能只在
    // "来源已清空"时回填。穿戴预设1后切到预设2：槽位对象里还残留着预设1
    // 穿戴装扮的来源（kind=0 + Worn 槽 0/1/3），CMD2064 sender 把这些残留
    // 原样发出去，服务端就按它们把预设1的头部/帽子/上衣存进预设2 —— 表现
    // 就是"预设2只脱了腰带，其他装备却变成预设1的"。
    // 模板一致 = 这一槽没被玩家改动，用记录来源覆盖是安全的；模板不一致
    // （新增/替换/删除）在上面已提前 return，玩家的新来源不会被冲掉。
    std::memcpy(slot + 0x40, record + 0x40, 9);
    char line[160];
    std::snprintf(line, sizeof(line), "avatar_preset_source_synced slot=%d template=%d",
                  slotIndex, templateId);
    logLine(line);
}

// 从页对象 +0x28 的树根开始回填。页对象由 getPage 返回，窗口就是 getPage 的第一个参数。
static void appPresetRestorePresetSources(void* window, void* page) {
    if (!window || !page || !appPresetReadable(page, 0x30)) return;
    void** holder = *reinterpret_cast<void***>(reinterpret_cast<char*>(page) + 0x28);
    if (!holder || !appPresetReadable(holder, sizeof(void*))) return;
    void* visited[64];
    int count = 0;
    appPresetRestorePresetNode(window, *holder, visited, count, 0);
}

// 共用取页函数 hook：页对象首字节就是三个 sender 与改名 ACK 用的页号字段。
static void* __fastcall appPresetHookedGetPage(void* control, int index) {
    void* page = appPresetOriginalGetPage ? appPresetOriginalGetPage(control, index) : nullptr;
    if (appPresetActive.load() && page && index >= 0 && index <= 9 && appPresetWritable(page, 4)) {
        // 三个 sender 读首字节，改名 ACK handler 0x143358d81 用 cmp dword [r8],r9d
        // 比较整个 dword；必须写满 4 字节，否则高位残留会让 ACK 匹配不到页对象。
        std::uint32_t* field = reinterpret_cast<std::uint32_t*>(page);
        std::uint32_t want = static_cast<std::uint32_t>(index + 1);
        if (*field != want) {
            *field = want;
            char line[200];
            std::snprintf(line, sizeof(line), "avatar_preset_page_fix index=%d page=%u pageobj=%p",
                          index, static_cast<unsigned>(want), page);
            logLine(line);
        }
        // 保存 sender 紧接着就会读槽位对象的来源字段；先按当前页记录回填。
        appPresetRestorePresetSources(control, page);
    }
    return page;
}

// 改名 sender hook：临时把 [window+0x5e8] 写成真实页号，调用原函数后恢复。
static bool __fastcall appPresetHookedRename(void* window) {
    int index = appPresetActive.load() ? appPresetCurrentIndex() : -1;
    unsigned char page = index >= 0 ? static_cast<unsigned char>(index + 1) : 0;
    unsigned char previous = 0;
    bool restored = false;
    if (window && page && appPresetWritable(reinterpret_cast<char*>(window) + kAppPresetRenamePageOff, 1)) {
        unsigned char* field = reinterpret_cast<unsigned char*>(reinterpret_cast<char*>(window) + kAppPresetRenamePageOff);
        previous = *field;
        *field = page;
        restored = true;
    }
    bool result = appPresetOriginalRename ? appPresetOriginalRename(window) : false;
    if (restored) {
        *reinterpret_cast<unsigned char*>(reinterpret_cast<char*>(window) + kAppPresetRenamePageOff) = previous;
    }
    return result;
}

static bool appPresetGuard(const void* target, const unsigned char* expected, std::size_t size,
                           const char* name) {
    if (!appPresetReadable(target, size) || std::memcmp(target, expected, size) != 0) {
        char line[160];
        std::snprintf(line, sizeof(line), "avatar_preset_guard=%s", name);
        logLine(line);
        return false;
    }
    return true;
}

// 安装：成功返回 true。任一守卫失败则不安装，保持原行为。
static bool installAvatarPresetPage(unsigned char* image) {
    appPresetGlobalSlot = image + kAppPresetGlobalWindowRva;
    appPresetGetControlFn = image + kAppPresetGetControlRva;
    appPresetGetPageTarget = image + kAppPresetGetPageRva;
    appPresetRenameTarget = image + kAppPresetRenameRva;

    const unsigned char renamePrologue[] = {0x48,0x8b,0xc4,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x81,0xec,0x80};
    const unsigned char renamePageRead[] = {0x0f,0xb6,0x91,0xe8,0x05,0x00,0x00};
    const unsigned char getPagePrologue[]= {0x40,0x53,0x48,0x83,0xec,0x30,0x48,0xc7,0x44,0x24,0x20,0xfe,0xff,0xff,0xff,0x48};
    if (!appPresetGuard(appPresetRenameTarget, renamePrologue, sizeof(renamePrologue), "rename_prologue_changed") ||
        !appPresetGuard(image + 0x345f72f, renamePageRead, sizeof(renamePageRead), "rename_page_field_changed") ||
        !appPresetGuard(appPresetGetPageTarget, getPagePrologue, sizeof(getPagePrologue), "getpage_changed") ||
        !appPresetReadable(appPresetGlobalSlot, sizeof(void*)) ||
        !appPresetReadable(appPresetGetControlFn, 1)) {
        removeAvatarPresetPage(); return false;
    }

    if (MH_CreateHook(appPresetGetPageTarget, reinterpret_cast<void*>(&appPresetHookedGetPage),
                      reinterpret_cast<void**>(&appPresetOriginalGetPage)) != MH_OK ||
        !appPresetOriginalGetPage) {
        logLine("avatar_preset_hook=getpage_create_failed");
        removeAvatarPresetPage(); return false;
    }
    if (MH_CreateHook(appPresetRenameTarget, reinterpret_cast<void*>(&appPresetHookedRename),
                      reinterpret_cast<void**>(&appPresetOriginalRename)) != MH_OK ||
        !appPresetOriginalRename) {
        logLine("avatar_preset_hook=rename_create_failed");
        removeAvatarPresetPage(); return false;
    }
    if (MH_EnableHook(appPresetGetPageTarget) != MH_OK ||
        MH_EnableHook(appPresetRenameTarget) != MH_OK) {
        logLine("avatar_preset_hook=enable_failed");
        removeAvatarPresetPage(); return false;
    }

    appPresetActive.store(true);
    logLine("avatar_preset_install=ok getpage+rename MinHook page from index+1");
    return true;
}

static void removeAvatarPresetPage() {
    appPresetActive.store(false);
    if (appPresetGetPageTarget) { MH_DisableHook(appPresetGetPageTarget); MH_RemoveHook(appPresetGetPageTarget); appPresetGetPageTarget = nullptr; }
    if (appPresetRenameTarget) { MH_DisableHook(appPresetRenameTarget); MH_RemoveHook(appPresetRenameTarget); appPresetRenameTarget = nullptr; }
    appPresetOriginalGetPage = nullptr;
    appPresetOriginalRename = nullptr;
    appPresetGlobalSlot = nullptr;
    appPresetGetControlFn = nullptr;
}
