@echo off
setlocal enabledelayedexpansion
rem ---------------------------------------------------------------------------
rem account-login.cmd - DFO 115us 网关的账号登录器（ADR-004 票据认证）
rem
rem 它做三件事
rem   1. 探账号接口：            GET   账号接口/api/healthz
rem   2. 注册 / 设口令 / 登录：   POST  账号接口/api/account/...
rem   3. 拿到票据后按实机启动脚本的同一格式拉起客户端：
rem        DFO.exe "3?IP?端口?账号名?票据?0?0?30?0?0?0"
rem      第 4 段是账号名，第 5 段是票据，其余各段与你现在双击的启动脚本逐字节一致。
rem
rem 什么时候必须用它
rem   随代码发布的默认档 configs\pvf-default.json 已经写了 DFO_ACCOUNT_AUTH=1，
rem   正常起服就是开着账号认证的，这里不用再做任何设置。前提是跑的服务端程序
rem   含这段认证代码（用「1.构建服务端.cmd」从当前源码重出来的都可以）。
rem   命令行第 5 段还是 32 个 0 的老启动方式会被服务端拒，客户端要靠这个登录器起来。
rem   想退回「按登录包里的账号名自动建号」，把默认档那一键改成 0 再起服。
rem
rem 服务端的判定写在 events.jsonl 里（服务端那台机器的 runtime\roles_*\ 目录下）
rem   通过：account_login_bound，带 via=ticket 和 account=账号名
rem   拒绝：login_refused，登录应答首字节变 0，客户端停在登录界面
rem
rem 放置：仓库里就在**根目录**（与 1.构建服务端.cmd 那四个入口同级，业主 2026-10-28 定）；
rem   分发给玩家时把这个文件拷到客户端根目录（和 DFO.exe 同级）双击即可。客户端目录依次按
rem   DFO_CLIENT_DIR 环境变量、本目录的 DFO.exe、仓库 server\launcher.local.json 来定，
rem   不写死任何一台机器的路径。
rem   服务端不在本机时：改下面三行默认值，或先设 ACCOUNT_API、GATEWAY_HOST、
rem   GATEWAY_PORT 再起这个文件（分发给玩家时改成内网地址）。
rem
rem 用法
rem   account-login.cmd                     交互菜单。首页只有两条：注册账号、登录游戏。
rem                                         登录成功之后才有功能页（再起一个客户端 / 改口令 /
rem                                         退出账号），这一页一直可用，要手动选「退出账号」
rem                                         才回到首页。只取票和探接口这两个动作只在一次性
rem                                         形态里有（login / check），菜单里不占位。
rem   account-login.cmd check               只探账号接口
rem   account-login.cmd register     账号 口令       注册新账号
rem   account-login.cmd setpassword  账号 新口令 [旧口令]  设或改口令（已有口令的必须带旧口令）
rem   account-login.cmd login        账号 [口令]     登录，只打印票据
rem   account-login.cmd loginstart   账号 [口令]     登录并拉起客户端
rem   一次性形态不走菜单，登录后那条状态也不建立；分发时按需要的模式写进批处理里调用即可。
rem   退出码：0 成功，1 接口或账号失败，2 环境不对（找不到 curl 或客户端目录）
rem   账号名和口令请用 ASCII 字符（账号名只允许字母数字下划线连字符，口令 8 到 64 位且不含空格）。
rem   登录这一条的口令可以不给（菜单里就是口令栏直接回车）：还没有口令摘要的账号——开认证之前
rem   由登录包自动建出来的那批，角色存档都挂在上面——空口令即凭据，服务端对这类账号报了口令
rem   反而拒。注册和设口令仍然必须输口令。
rem
rem 编码要求（改这个文件前先看完，改错了会直接跑不起来）
rem   本文件是 GBK/ANSI + CRLF，没有 BOM，也没有 chcp。业主 2026-10-28 要「登录器中文」，
rem   这是根 AGENTS.md §0.4.2「.cmd 用 UTF-8 不带 BOM + chcp 65001 + 整份纯 ASCII」的例外。
rem   依据是本机实测：UTF-8 中文加 chcp 65001 时，cmd 按字节偏移续读批处理会落在多字节
rem   中间，中文行被从中间劈开、后半截当成命令执行（实测报「'...' is not recognized」），
rem   文件越大越明显；同一份内容改成 GBK 且不动代码页，逐行都正常。
rem   所以别用 UTF-8 编辑器直接存这个文件，也别加 chcp。改法：按 GBK 存，或者
rem   iconv -f UTF-8 -t GBK 转出来再覆盖，行尾保持 CRLF。
rem   服务端的 JSON 应答是 UTF-8，本文件只在需要时取里面的 ASCII 字段（account_id、ticket），
rem   原样打印会乱码，所以不打印应答全文。
rem   HTTP 客户端按三条顺序取：本目录的 curl.exe、本目录 curl\curl.exe、PATH 里的 curl.exe
rem   （Windows 10 自带第三个；Windows 7 没有，分发时把 curl\ 那一叠和这个文件放同级即可）。
rem   cmd 没有隐藏输入，口令是可见的，只写进临时请求文件，
rem   用完即删。
rem ---------------------------------------------------------------------------

rem 服务端不在本机时改这三行；环境变量优先于这里的默认值。
if not defined ACCOUNT_API  set "ACCOUNT_API=http://127.0.0.1:7301"
if not defined GATEWAY_HOST set "GATEWAY_HOST=127.0.0.1"
if not defined GATEWAY_PORT set "GATEWAY_PORT=7001"

set "HERE=%~dp0"
rem 临时文件名字带一次性随机后缀：双开时要同时开两个登录器窗口，固定名会让两边读写同一批
rem 文件（把对方刚取到的票读成自己的，或把对方的应答当成自己的判定）。
set "RUNTAG=%RANDOM%%RANDOM%"
set "BODY=%TEMP%\dfo-account-login-%RUNTAG%-reply.json"
set "REQ=%TEMP%\dfo-account-login-%RUNTAG%-request.json"
set "STAT=%TEMP%\dfo-account-login-%RUNTAG%-status.txt"

rem curl 的取值顺序：本目录的 curl.exe、本目录 curl\ 子目录、PATH（Windows 10 自带第三个）。
set "CURL="
if exist "%HERE%curl.exe" set "CURL=%HERE%curl.exe"
if not defined CURL if exist "%HERE%curl\curl.exe" set "CURL=%HERE%curl\curl.exe"
if not defined CURL where curl.exe >nul 2>nul && set "CURL=curl.exe"
if not defined CURL goto no_curl

rem 客户端目录的取值顺序：DFO_CLIENT_DIR、和这个文件同目录的 DFO.exe、仓库的档。
set "CLIENT_DIR="
if defined DFO_CLIENT_DIR set "CLIENT_DIR=%DFO_CLIENT_DIR%"
if not defined CLIENT_DIR if exist "%HERE%DFO.exe" set "CLIENT_DIR=%HERE:~0,-1%"

set "ROOT="
rem 这个文件自己就在仓库根（与 4 个入口 .cmd 同级，业主 2026-10-28 定），所以先按本目录找，
rem 再按上级找——拷到客户端根目录时本目录没有仓库档，就会走到 no_config/客户端同级那条路。
for %%C in ("%HERE%." "%HERE%.." "%HERE%..\.." "%HERE%..\..\..") do (
  if not defined ROOT if exist "%%~fC\server\launcher.local.json" set "ROOT=%%~fC"
)

if defined CLIENT_DIR goto client_checked
if not defined ROOT goto no_config
set "CFG=%ROOT%\server\launcher.local.json"
set "LINE="
for /f "usebackq delims=" %%L in (`findstr /i /c:"client_dir" "%CFG%"`) do set "LINE=%%L"
if not defined LINE goto no_client
set "LINE=!LINE:*:=!"
set "LINE=!LINE:"=!"
set "LINE=!LINE:,=!"
set "LINE=!LINE:/=\!"
for /f "tokens=* delims= " %%X in ("!LINE!") do set "CLIENT_DIR=%%X"

:client_checked
if not exist "%CLIENT_DIR%\DFO.exe" goto no_client

rem 只报接口和网关这两个地址；仓库位置、本目录、客户端目录不显示（业主 2026-10-28「无需显示目录路径」），
rem 它们仍然照前面那三条规则解析，只是不占画面。
echo 账号接口       ：%ACCOUNT_API%
echo 客户端连的网关 ：%GATEWAY_HOST%:%GATEWAY_PORT%

if not "%~1"=="" goto argv
goto menu

:argv
set "ONE_SHOT=1"
set "USER_IN=%~2"
set "PASS_IN=%~3"
set "OLD_IN=%~4"
if /i "%~1"=="check"       goto op_run
if /i "%~1"=="register"    goto op_run
if /i "%~1"=="setpassword" goto op_run
if /i "%~1"=="login"       goto op_run
if /i "%~1"=="loginstart"  goto op_run
echo 不认的模式：%~1
exit /b 2

:op_run
call :dispatch %~1
exit /b !ERRORLEVEL!

:menu
rem 两级菜单（业主 2026-10-28 口径：首页只有「注册账号」和「登录游戏」；登录之后才有其它选项，
rem 并且必须手动选「退出账号」才收回去）。登录状态就是 LOGGED_IN + ACCOUNT 两个变量：
rem 置上之后每一轮都从 :menu 的功能页走，账号和口令沿用这一次登录输入的值，不再重复问。
if not defined LOGGED_IN goto menu_front
echo.
echo 当前账号：%ACCOUNT%
echo   1  再起一个客户端（同账号会把上一个顶掉，这是服务端定的单会话）
echo   2  改这个账号的口令
echo   3  退出账号，回到首页（换一个账号起客户端走这条）
echo   0  退出登录器
set "CHOICE="
set /p CHOICE=请选择: 
if "%CHOICE%"=="0" goto finish
if "%CHOICE%"=="3" goto signout
if "%CHOICE%"=="1" goto m_loginstart
if "%CHOICE%"=="2" goto m_setpassword
echo 只能选 0 到 3
goto menu

:menu_front
rem 首页只有两条，注册和登录之外的动作在这个状态下根本不出来。每轮丢掉上一轮的输入，
rem 免得输过一次账号之后所有动作都沿用那个账号（业主 2026-10-28 报过的那条）。
set "USER_IN="
set "PASS_IN="
set "PASS_IN_NONE="
set "OLD_IN="
echo.
echo   1  注册账号
echo   2  登录游戏
echo   0  退出
set "CHOICE="
set /p CHOICE=请选择: 
if "%CHOICE%"=="0" goto finish
if "%CHOICE%"=="1" goto f_register
if "%CHOICE%"=="2" goto f_loginstart
echo 只能选 0、1、2
goto menu_front

:f_register
rem 注册只建账号，不算登录：这一条不会置登录状态，注册完还是停在首页。
call :do_register
goto menu_front

:f_loginstart
rem 账号名和口令由 :take_ticket 里的 ask_credentials login 一起问（登录这一条允许口令栏空回车，
rem 所以这里不能再提前问一遍：空回车会被那道没有参数的判据当成「什么都没输」挡回去）。
call :do_loginstart
if errorlevel 1 goto menu_front
set "LOGGED_IN=1"
set "ACCOUNT=%USER_IN%"
echo 已登录：%ACCOUNT%。下面的选项一直可用，要换账号就选 3 退出账号。
goto menu

:signout
rem 手动退出账号：清掉登录状态和这一轮的凭据，回到首页。票据本身不用管，
rem 服务端那边是「一个账号只留一张活跃票」，下一次取票自动顶掉旧的。
set "LOGGED_IN="
set "ACCOUNT="
set "USER_IN="
set "PASS_IN="
set "PASS_IN_NONE="
set "OLD_IN="
echo 已退出账号，回到首页。
goto menu_front

:m_loginstart
call :do_loginstart
goto menu

:m_setpassword
rem 改口令必须重新输新口令：沿用登录时那个口令会让人以为改的是它（登录状态里账号是同一个，
rem 口令不是）。旧口令那栏照常问，没设过口令的账号直接回车。
rem PASS_IN_NONE 也一起清掉：那是「这个账号没口令」的登录状态，改口令时新口令仍然必须输。
set "PASS_IN="
set "PASS_IN_NONE="
set "OLD_IN="
call :do_setpassword
goto menu

:finish
call :clean
endlocal
exit /b 0

rem 一次性形态的分发：模式名就是要调的子程序名。
:dispatch
set "ACTION=%~1"
if /i "%ACTION%"=="check"       call :do_check       & exit /b !ERRORLEVEL!
if /i "%ACTION%"=="register"    call :do_register    & exit /b !ERRORLEVEL!
if /i "%ACTION%"=="setpassword" call :do_setpassword & exit /b !ERRORLEVEL!
if /i "%ACTION%"=="login"       call :do_login       & exit /b !ERRORLEVEL!
if /i "%ACTION%"=="loginstart"  call :do_loginstart  & exit /b !ERRORLEVEL!
echo 不认的模式：%ACTION%
exit /b 2

:do_check
call :probe_api
if errorlevel 1 exit /b 1
echo 账号接口正常
exit /b 0

:do_register
call :probe_api || exit /b 1
call :ask_credentials || exit /b 1
call :post api/account/register || exit /b 1
if "!HTTP!"=="201" goto register_ok
if "!HTTP!"=="409" (
  echo 注册被拒：账号名已经被占用。
  exit /b 1
)
if "!HTTP!"=="400" (
  echo 注册被拒：账号名和口令在本地已经按服务端的规则过了一遍，接口还回 400，
  echo 那只剩一种解释——这个服务端程序不认这条请求体，也就是服务端和登录器不是同一套构建。
  echo 用「1.构建服务端.cmd」从当前源码重新构建再起服，再试一次。
  exit /b 1
)
echo 注册没走通，接口返回的 HTTP 状态是 !HTTP!
exit /b 1

:register_ok
call :pick
echo 注册成功：%USER_IN% 现在可以用口令登录了（account_id=!VALUE!）。
exit /b 0

:do_setpassword
call :probe_api || exit /b 1
call :ask_credentials || exit /b 1
call :ask_old_password || exit /b 1
call :post api/account/password || exit /b 1
if "!HTTP!"=="200" goto setpassword_ok
if "!HTTP!"=="401" (
  echo 改口令被拒：旧口令不对。这个账号已经有口令了；真正没口令的账号首次设置时旧口令那一栏直接回车。
  echo 一次性形态把旧口令放在第 4 个参数：account-login.cmd setpassword 账号 新口令 旧口令
  exit /b 1
)
if "!HTTP!"=="404" (
  echo 设口令被拒：账号不存在。登录包自动建出来的账号要先起过一次服、并被客户端登录过才有这一行。
  exit /b 1
)
if "!HTTP!"=="400" (
  echo 设口令被拒：账号名和新口令在本地已经按服务端的规则过了一遍，接口还回 400，
  echo 那只剩一种解释——这个服务端程序不认这条请求体，也就是服务端和登录器不是同一套构建。
  echo 用「1.构建服务端.cmd」从当前源码重新构建再起服，再试一次。
  exit /b 1
)
echo 设口令没走通，接口返回的 HTTP 状态是 !HTTP!
exit /b 1

:setpassword_ok
call :pick
echo 口令已设置：%USER_IN% 的 account_id 还是 !VALUE!，角色和存档在同一行上，没有搬家。
exit /b 0

:do_login
call :take_ticket || exit /b 1
echo 票据：%TICKET%
echo 没有启动客户端。
exit /b 0

:do_loginstart
call :take_ticket || exit /b 1
set "PAYLOAD=3?%GATEWAY_HOST%?%GATEWAY_PORT%?%USER_IN%?%TICKET%?0?0?30?0?0?0"
echo 拉起客户端，命令行第 5 段换成刚取到的票据：
echo   DFO.exe "!PAYLOAD!"
pushd "%CLIENT_DIR%"
start "" DFO.exe "!PAYLOAD!"
popd
rem 这里只说「判定去哪读、两条判据分别长什么样」。上一版把「通过」和「拒绝」两行并排打出来，
rem 一次成功的启动看着就像被拒（业主 2026-10-28 就是这么报上来的）；绝对路径也不打了，
rem 同一天定「无需显示目录路径」，服务端会话目录那一长串名字本身就没可读性。
echo.
echo 判定记在服务端会话目录的 events.jsonl 里（runtime 下 roles_ 开头、时间最新那一份）：
echo   account_login_bound 且 via=ticket  这张票核销成功，客户端能进城镇就是它
echo   login_refused                      票没核销成功，客户端停在登录界面
exit /b 0

:take_ticket
set "TICKET="
call :probe_api || exit /b 1
call :ask_credentials login || exit /b 1
call :post api/account/login || exit /b 1
if not "!HTTP!"=="200" goto login_refused
rem 应答形如 {"ticket":"32 个 hex",...}。按冒号切出第二段之后，先把引号和空格都删掉，再在
rem 第一个逗号处截断，最后要求正好 32 个字符。三步各挡一种情况：尾巴上还挂着 JSON 的其余字段、
rem 应答里的冒号后面带一个空格（服务端现在是紧凑 JSON，但经代理/美化过就会多这个空格，
rem 实测那种应答原来会被切成「一个空格 + 31 位」还照样塞进命令行，客户端起来直接被拒）、
rem 以及票据长度不是 32。不依赖字段顺序。
for /f "usebackq tokens=2 delims=:" %%T in ("%BODY%") do set "TICKET=%%T"
set "TICKET=!TICKET:"=!"
set "TICKET=!TICKET: =!"
for /f "tokens=1 delims=," %%X in ("!TICKET!") do set "TICKET=%%X"
if not defined TICKET goto ticket_missing
if "!TICKET:~31,1!"=="" goto ticket_short
if not "!TICKET:~32,1!"=="" goto ticket_short
exit /b 0

:login_refused
if "!HTTP!"=="401" (
  echo 登录被拒：这个账号已经有口令、刚才那串口令错了；或者它还没设过口令，可口令那一栏多打了字符。
  echo 还没设过口令的账号——也就是开认证之前由登录包自动建出来的那些——口令那一栏直接回车就能登录。
  echo 要给它设一个口令：登录之后选功能页的 2 改这个账号的口令，
  echo 或者一次性形态 account-login.cmd setpassword 账号 新口令，旧口令那栏留空。
  exit /b 1
)
if "!HTTP!"=="400" (
  echo 登录被拒：账号名和口令在本地已经按服务端的规则过了一遍，接口还回 400，
  echo 那只剩一种解释——这个服务端程序不认这条请求体，也就是服务端和登录器不是同一套构建。
  echo 用「1.构建服务端.cmd」从当前源码重新构建再起服，再试一次。
  exit /b 1
)
echo 登录被拒，接口返回的 HTTP 状态是 !HTTP!
exit /b 1

:ticket_short
echo 登录应答了，但票据字段不是正好 32 个字符，登录器没有拿它去启动客户端：
type "%BODY%"
echo.
exit /b 1

:ticket_missing
echo 登录应答了，但应答里没有找到票据：
type "%BODY%"
echo.
exit /b 1

:ask_credentials
rem %~1 = login 时口令栏空回车是合法取值：还没有口令摘要的账号（登录包自动建出来的那批）
rem 本来就没口令，靠空口令取票（业主 2026-11-01 口径，服务端 internal/account/service.go 的
rem Login 用同一条判据，这类账号报了口令反而拒）。注册和设口令不带这个参数，仍必须输口令。
if defined PASS_IN_NONE exit /b 0
if defined USER_IN goto ask_password
set "USER_IN="
set /p USER_IN=账号名: 
if not defined USER_IN goto user_empty
:ask_password
if defined PASS_IN goto ask_rules
set "PASS_IN="
if /i not "%~1"=="login" goto ask_password_prompt
rem 一次性形态没带口令参数就是「这个账号没有口令」，不再问第二遍：分发时玩家那条批处理
rem 写成 account-login.cmd loginstart 账号 就可以免口令直接起。
if defined ONE_SHOT exit /b 0
echo 这个账号如果还没设过口令，口令那一栏直接回车。
:ask_password_prompt
set /p PASS_IN=口令（8 到 64 位、不含空格、输入可见）: 
if defined PASS_IN goto ask_rules
if /i not "%~1"=="login" goto pass_empty
rem 空回车 = 这个账号没有口令。记成一条状态，登录成功后的「再起一个客户端」沿用同一个
rem 空凭据（cmd 里 set VAR= 等于删变量，空串没法当值沿用，所以用单独一个标记位）。
set "PASS_IN_NONE=1"
exit /b 0
:ask_rules
rem 账号名不合规则、口令不合规则、请求体解码失败，服务端都回 400，混在一条提示里就只能猜
rem （业主 2026-10-28 看到的那条「新口令不合规则」就是这么来的）。本地先按同一套判据过一遍：
rem 账号名 = internal/accountname（1~32 个字母数字下划线连字符），口令 = internal/account 的
rem ValidPassword（8~64 位、不含空白）。剩下的 400 才只剩「请求体不被这个服务端接受」一种解释。
rem 判据实测：echo 串|findstr /r /x 字符类能挡住尾随空格和加号；!VAR:~7,1! 判不足 8 位；
rem 把某个字符删掉之后串变了就说明里面有这个字符；空回车时变量根本没定义，必须先查 defined，
rem 否则 !PASS_IN:"=! 会留下字面量 "（实测），反倒报成「口令里有引号」。
echo(!USER_IN!| findstr /r /x "[A-Za-z0-9_-][A-Za-z0-9_-]*" >nul
if errorlevel 1 goto name_rules
if not "!USER_IN:~31,1!"=="" goto name_rules
if "!PASS_IN:~7,1!"=="" goto pass_short
if not "!PASS_IN:~63,1!"=="" goto pass_long
set TJ=!PASS_IN: =!
if not "!TJ!"=="!PASS_IN!" goto pass_space
set TJ=!PASS_IN:	=!
if not "!TJ!"=="!PASS_IN!" goto pass_space
set TJ=!PASS_IN:"=!
if not "!TJ!"=="!PASS_IN!" goto json_char
set TJ=!PASS_IN:\=!
if not "!TJ!"=="!PASS_IN!" goto json_char
exit /b 0

:user_empty
echo 账号名那一栏什么都没输（空回车），登录器没有发请求。
exit /b 1

:name_rules
echo 账号名不合规则：只能用字母、数字、下划线、连字符，长度 1 到 32 个字符。
echo 末尾多打一个空格、或用中文和其它符号都会被这一条挡住，不用等服务端回 400。
exit /b 1

:pass_empty
echo 口令那一栏什么都没输（空回车），登录器没有发请求：注册和设口令都必须输口令。
echo 只有「登录游戏」这一条允许空回车，那是还没设过口令的账号的合法取值。
exit /b 1

:pass_short
echo 口令不足 8 个字符，登录器没有发请求。空格也算一个字符。
exit /b 1

:pass_long
echo 口令超过 64 个字符，登录器没有发请求。
exit /b 1

:pass_space
echo 口令里有空格或制表符，登录器没有发请求：服务端见空白直接判 400，换一个不含空白的口令。
exit /b 1

:json_char
echo 口令里有英文引号或反斜杠，登录器不能安全地把它放进请求体（会破坏 JSON）。
echo 换一个不含这两个字符的口令。
exit /b 1

rem 只有改口令这一条要旧口令：账号已经有摘要时，服务端只接受带正确旧口令的修改；
rem 还没设过口令的账号（自动建出来的开发账号）首次设置时这一栏直接回车。
rem 一次性形态把旧口令放在第 4 个参数上：setpassword 账号 新口令 [旧口令]。
:ask_old_password
if defined OLD_IN goto ask_old_done
if defined ONE_SHOT goto ask_old_done
set "OLD_IN="
set /p OLD_IN=旧口令（这个账号还没设过口令就直接回车）: 
:ask_old_done
exit /b 0

rem 发一次 POST：应答体进 BODY，HTTP 状态进 STAT 再读成 HTTP。
rem 状态码是唯一可靠的判据 - 应答体是 UTF-8 的 JSON，本文件是 GBK，直接打印会乱码，
rem 所以只按状态码分支，需要 id 时再取 ASCII 字段。
:post
set "ENDPOINT=%~1"
rem 改口令这条要带 old_password；注册和登录的请求体多出这个字段会被服务端直接判 400
rem （接口只认已知字段），所以按端点分两种体。
if /i not "%ENDPOINT%"=="api/account/password" goto post_plain
>"%REQ%" echo {"username":"!USER_IN!","old_password":"!OLD_IN!","password":"!PASS_IN!"}
goto post_send
:post_plain
>"%REQ%" echo {"username":"!USER_IN!","password":"!PASS_IN!"}
:post_send
call :fresh_files
>"%STAT%" "%CURL%" -s -m 15 -H "Content-Type: application/json" --data-binary "@%REQ%" -o "%BODY%" -w "%%{http_code}" "%ACCOUNT_API%/%ENDPOINT%"
if errorlevel 1 (
  echo 请求 %ACCOUNT_API%/%ENDPOINT% 没走通：探活能通、这一次调用不通。
  exit /b 1
)
if not exist "%STAT%" goto api_down
set "HTTP="
set /p HTTP=<"%STAT%"
if not defined HTTP goto api_down
exit /b 0

rem curl -o 在连接本身失败时不会动输出文件，所以 %TEMP% 里上一次留下的应答和状态会被
rem 当成本次的结果：没人监听也报「账号接口正常」，被拒的登录还可能回吐旧票据。
:fresh_files
if exist "%BODY%" del "%BODY%" >nul 2>nul
if exist "%STAT%" del "%STAT%" >nul 2>nul
exit /b 0

rem 取应答里的 ASCII 字段值。成功应答的第一个键就是 account_id 或 ticket，Go 那边
rem map 会按字母序、struct 按声明序输出，所以按 { : , " 切第 2 段就能拿到值。
:pick
set "VALUE="
for /f "usebackq tokens=2 delims={:," %%V in ("%BODY%") do set "VALUE=%%V"
if defined VALUE set "VALUE=!VALUE:"=!"
exit /b 0

:probe_api
call :fresh_files
>"%STAT%" "%CURL%" -s -m 5 -o "%BODY%" -w "%%{http_code}" "%ACCOUNT_API%/api/healthz"
if errorlevel 1 goto api_down
if not exist "%STAT%" goto api_down
set "HTTP="
set /p HTTP=<"%STAT%"
if not "!HTTP!"=="200" goto api_unexpected
findstr /c:"ok" "%BODY%" >nul 2>nul
if errorlevel 1 goto api_unexpected
exit /b 0

:api_down
echo 账号接口 %ACCOUNT_API% 没有应答。
echo 默认档就是开着账号认证的，按这三条查：
echo   1 服务端网关在跑
echo   2 跑的是「1.构建服务端.cmd」从当前源码重出来的网关；旧的服务端程序不认
echo     这一档里的账号键，也就不会开这个接口
echo   3 接口地址要指向跑网关的那台机器：默认 http://127.0.0.1:7301，
echo     服务端在别处就用 ACCOUNT_API 覆盖
echo 把默认档那一键设成 0 起服的，服务端根本不查票据，这个登录器也就不需要了。
exit /b 1

:api_unexpected
echo 账号接口应答不是预期的样子（HTTP 状态 !HTTP!）。
exit /b 1

:no_curl
echo 错误：找不到 curl.exe。
echo Windows 10 自带，检查 PATH；Windows 7 及更早的系统不自带，
echo 把分发件里的 curl 目录整个拷到这个文件旁边（curl\curl.exe）再跑。
goto die

:no_config
echo 错误：这个文件所在目录往上没找到客户端目录，也没有仓库的 server\launcher.local.json。
echo 三条出路：把这个文件拷到 DFO.exe 所在目录再双击；留在仓库根目录里跑；
echo 或者先设 DFO_CLIENT_DIR 指到客户端目录。
goto die

:no_client
echo 错误：解析出来的客户端目录里没有 DFO.exe：%CLIENT_DIR%
echo 把这个文件拷到 DFO.exe 所在目录，或者用 DFO_CLIENT_DIR 指到真正的客户端目录。
goto die

:die
call :clean
rem 双击（没带参数）时不 pause 的话，窗口会在你看到原因之前就关掉。
if "%~1"=="" pause
exit /b 2

:clean
if exist "%REQ%"  del "%REQ%"  >nul 2>nul
if exist "%BODY%" del "%BODY%" >nul 2>nul
if exist "%STAT%" del "%STAT%" >nul 2>nul
exit /b 0
