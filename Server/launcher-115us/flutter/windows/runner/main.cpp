#include <winsock2.h>
#include <ws2tcpip.h>
#include <iphlpapi.h>
#include <shellapi.h>
#include <flutter/dart_project.h>
#include <flutter/flutter_view_controller.h>
#include <windows.h>
#include <algorithm>
#include <memory>
#include <shlobj.h>
#include <vector>

#include "flutter_window.h"
#include "utils.h"

namespace {
bool IsLanHostAddressConfigured() {
  ULONG size = 0;
  ULONG status = GetAdaptersAddresses(AF_INET, GAA_FLAG_SKIP_ANYCAST |
      GAA_FLAG_SKIP_MULTICAST | GAA_FLAG_SKIP_DNS_SERVER, nullptr, nullptr, &size);
  if (status != ERROR_BUFFER_OVERFLOW || size == 0) return false;
  std::vector<unsigned char> buffer(size);
  auto* adapters = reinterpret_cast<IP_ADAPTER_ADDRESSES*>(buffer.data());
  status = GetAdaptersAddresses(AF_INET, GAA_FLAG_SKIP_ANYCAST |
      GAA_FLAG_SKIP_MULTICAST | GAA_FLAG_SKIP_DNS_SERVER, nullptr, adapters, &size);
  if (status != NO_ERROR) return false;
  IN_ADDR host_address{};
  if (InetPtonA(AF_INET, "192.168.1.2", &host_address) != 1) return false;
  for (auto* adapter = adapters; adapter; adapter = adapter->Next) {
    if (adapter->OperStatus != IfOperStatusUp) continue;
    for (auto* address = adapter->FirstUnicastAddress; address; address = address->Next) {
      if (address->Address.lpSockaddr &&
          address->Address.lpSockaddr->sa_family == AF_INET &&
          reinterpret_cast<sockaddr_in*>(address->Address.lpSockaddr)->sin_addr.s_addr == host_address.s_addr) {
        return true;
      }
    }
  }
  return false;
}

bool IsProcessElevated() {
  HANDLE token = nullptr;
  if (!OpenProcessToken(GetCurrentProcess(), TOKEN_QUERY, &token)) return false;
  TOKEN_ELEVATION elevation{};
  DWORD size = 0;
  const bool elevated = GetTokenInformation(token, TokenElevation, &elevation,
      sizeof(elevation), &size) && elevation.TokenIsElevated != 0;
  CloseHandle(token);
  return elevated;
}

int RelaunchAsAdministrator() {
  wchar_t executable[MAX_PATH]{};
  const DWORD length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
  if (length == 0 || length >= MAX_PATH) {
    MessageBoxW(nullptr, L"无法定位登录器程序。", L"DNF_Start · 115US", MB_OK | MB_ICONERROR);
    return 1;
  }
  SHELLEXECUTEINFOW request{};
  request.cbSize = sizeof(request);
  request.fMask = SEE_MASK_NOCLOSEPROCESS;
  request.lpVerb = L"runas";
  request.lpFile = executable;
  request.nShow = SW_SHOWNORMAL;
  if (!ShellExecuteExW(&request)) {
    const DWORD error = GetLastError();
    if (error == ERROR_CANCELLED) return 0;
    MessageBoxW(nullptr, L"主机需要管理员权限才能配置局域网连接。请重新启动登录器。",
        L"DNF_Start · 115US", MB_OK | MB_ICONERROR);
    return 1;
  }
  if (request.hProcess) CloseHandle(request.hProcess);
  return 0;
}
}  // namespace

int APIENTRY wWinMain(_In_ HINSTANCE instance, _In_opt_ HINSTANCE prev,
                      _In_ wchar_t *command_line, _In_ int show_command) {
  // The native UI must be single-instance too: a rejected second core used to
  // leave another Flutter process holding the same update directory open.
  const auto arguments = GetCommandLineArguments();
  const bool guard_check = arguments.size() == 1 && arguments[0] == "--verify-launch-guard";
  if (!guard_check && IsLanHostAddressConfigured() && !IsProcessElevated()) {
    return RelaunchAsAdministrator();
  }
  HANDLE raw_gate = CreateMutexW(nullptr, TRUE, L"Local\\DNF115US.Launcher.UI.v1");
  const bool duplicate = raw_gate && GetLastError() == ERROR_ALREADY_EXISTS;
  const auto closer = [](void* value) { if (value) CloseHandle(value); };
  std::unique_ptr<void, decltype(closer)> gate(raw_gate, closer);
  bool core_running = false;
  PWSTR local = nullptr;
  if (SUCCEEDED(SHGetKnownFolderPath(FOLDERID_LocalAppData, 0, nullptr, &local))) {
    const std::wstring path = std::wstring(local) + L"\\DNF115USLauncher\\instance.lock";
    CoTaskMemFree(local);
    HANDLE file = CreateFileW(path.c_str(), GENERIC_READ | GENERIC_WRITE, 0,
                             nullptr, OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL, nullptr);
    if (file == INVALID_HANDLE_VALUE) core_running = GetLastError() == ERROR_SHARING_VIOLATION;
    else CloseHandle(file);
  }
  if (!gate || duplicate || core_running) {
    if (!guard_check) {
      const auto existing = FindWindowW(nullptr, L"DNF_Start · 115US");
      if (existing) { ShowWindow(existing, SW_RESTORE); SetForegroundWindow(existing); }
    }
    return 2;
  }
  if (guard_check) return 0; // Headless verification, before COM/Flutter/window creation.
  // Attach to console when present (e.g., 'flutter run') or create a
  // new console when running with a debugger.
  if (!::AttachConsole(ATTACH_PARENT_PROCESS) && ::IsDebuggerPresent()) {
    CreateAndAttachConsole();
  }

  // Initialize COM, so that it is available for use in the library and/or
  // plugins.
  ::CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
  SetCurrentProcessExplicitAppUserModelID(L"DNF115US.Launcher");

  flutter::DartProject project(L"data");

  std::vector<std::string> command_line_arguments =
      GetCommandLineArguments();

  project.set_dart_entrypoint_arguments(std::move(command_line_arguments));

  FlutterWindow window(project);
  RECT work = {};
  SystemParametersInfo(SPI_GETWORKAREA, 0, &work, 0);
  const double scale = GetDpiForSystem() / 96.0;
  const auto available_width = static_cast<unsigned int>((work.right - work.left) / scale);
  const auto available_height = static_cast<unsigned int>((work.bottom - work.top) / scale);
  const auto width = std::min(1440u, available_width - 48u);
  const auto height = std::min(810u, available_height - 48u);
  Win32Window::Point origin((available_width - width) / 2u, (available_height - height) / 2u);
  Win32Window::Size size(width, height);
  if (!window.Create(L"DNF_Start · 115US", origin, size)) {
    return EXIT_FAILURE;
  }
  window.SetQuitOnClose(true);

  ::MSG msg;
  while (::GetMessage(&msg, nullptr, 0, 0)) {
    ::TranslateMessage(&msg);
    ::DispatchMessage(&msg);
  }

  ::CoUninitialize();
  return EXIT_SUCCESS;
}
