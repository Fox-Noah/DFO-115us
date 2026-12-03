use reqwest::{redirect::Policy, Client};
use serde_json::{json, Value};
use std::{net::TcpStream, path::PathBuf, process::Stdio, time::Duration};
#[cfg(windows)]
use std::os::windows::process::CommandExt;
use tauri::Emitter;
use tokio::{
    process::{Child, Command},
    sync::Mutex,
    time::sleep,
};

/// 115US 服务端进程。界面退出时与 GM 后台一起并发收掉。
#[derive(Default)]
pub struct GameHost(Mutex<Option<Child>>);

const DEFAULT_HOST: &str = "192.168.1.2";
const ACCOUNT_PORT: u16 = 7301;

fn game_host(host: &str) -> String {
    std::env::var("DFO_GATEWAY_HOST")
        .ok()
        .filter(|value| !value.trim().is_empty())
        .unwrap_or_else(|| {
            if host.trim().is_empty() {
                DEFAULT_HOST.to_owned()
            } else {
                host.to_owned()
            }
        })
}

fn game_port() -> u16 {
    std::env::var("DFO_GATEWAY_PORT")
        .ok()
        .and_then(|value| value.parse().ok())
        .unwrap_or(7001)
}

fn account_health_url(host: &str) -> String {
    std::env::var("DFO_ACCOUNT_API")
        .unwrap_or_else(|_| format!("http://{}:{}/api/healthz", game_host(host), ACCOUNT_PORT))
}

fn api_url(host: &str, path: &str) -> String {
    std::env::var("DFO_ACCOUNT_API")
        .unwrap_or_else(|_| format!("http://{}:{}{}", game_host(host), ACCOUNT_PORT, path))
}

fn client() -> Result<Client, String> {
    Client::builder()
        .no_proxy()
        .redirect(Policy::none())
        .connect_timeout(Duration::from_secs(3))
        .timeout(Duration::from_secs(20))
        .build()
        .map_err(|error| error.to_string())
}

fn normalize_root(directory: &str) -> Result<PathBuf, String> {
    let root = PathBuf::from(directory)
        .canonicalize()
        .map_err(|_| "所选游戏目录不可用")?;
    Ok(match root.to_str() {
        Some(value) if value.starts_with(r"\\?\UNC\") => PathBuf::from(format!(r"\\{}", &value[8..])),
        Some(value) => value.strip_prefix(r"\\?\").map(PathBuf::from).unwrap_or(root),
        None => root,
    })
}

async fn health_ok(host: &str) -> bool {
    let ok = match client() {
        Ok(client) => client,
        Err(_) => return false,
    };
    match ok.get(account_health_url(host)).send().await {
        Ok(response) => response.status().is_success(),
        Err(_) => false,
    }
}

async fn wait_health(host: &str, window: Option<&tauri::WebviewWindow>) -> Result<(), String> {
    if health_ok(host).await {
        return Ok(());
    }
    for step in 1..=60u32 {
        sleep(Duration::from_millis(1000)).await;
        if let Some(window) = window {
            let _ = window.emit(
                "launch-progress",
                json!({ "message": "正在启动 115US 服务端", "progress": 10 + step }),
            );
        }
        if health_ok(host).await {
            if let Some(window) = window {
                let _ = window.emit(
                    "launch-progress",
                    json!({ "message": "115US 服务端已就绪", "progress": 100 }),
                );
            }
            return Ok(());
        }
    }
    Err("服务端启动超时：账号接口 7301 未就绪".into())
}

#[tauri::command]
pub async fn start_server(
    window: tauri::WebviewWindow,
    host_state: tauri::State<'_, GameHost>,
    directory: String,
) -> Result<(), String> {
    if window.label() != "main" {
        return Err("请从主窗口启动服务".into());
    }
    if health_ok("").await {
        return Ok(());
    }
    let root = normalize_root(&directory)?;
    let server = root.join("Server");
    let launcher = server.join("server/work/dfo-lan/bin/dfolauncher.exe");
    if !launcher.is_file() {
        return Err("缺少服务端启动器 dfolauncher.exe".into());
    }
    let host_name = game_host("192.168.1.2");
    if TcpStream::connect((host_name.as_str(), game_port())).is_ok() {
        return Err(format!("网关端口 {} 已被占用，请先关闭占用该端口的服务", game_port()));
    }
    let mut command = Command::new(launcher);
    command
        .arg("launch")
        .arg("--server-only")
        .arg("--root")
        .arg(&server)
        .arg("--repair-profile")
        .arg("configs/pvf-default.fixed.local.json")
        .current_dir(server.join("server/work/dfo-lan"))
        .env("DFO_GATEWAY_PORT", game_port().to_string())
        .env("DFO_ACCOUNT_AUTH", "1")
        .env("DFO_ACCOUNT_LISTEN", format!("{}:7301", host_name))
        .env("DFO_GAME_LISTEN", format!("{}:55000", host_name))
        .env("DFO_ADVERTISE_HOST", &host_name)
        .env("DFO_PARTY_RELAY_HOST", &host_name)
        .env("DFO_CLIENT_DIR", &root)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .kill_on_drop(true);
    #[cfg(windows)]
    command.creation_flags(0x08000000);
    let child = command
        .spawn()
        .map_err(|error| format!("启动 115US 服务端失败：{}", error))?;
    *host_state.0.lock().await = Some(child);
    wait_health("", Some(&window)).await
}

#[tauri::command]
pub async fn account_login(
    window: tauri::WebviewWindow,
    directory: String,
    username: String,
    password: String,
    register: bool,
) -> Result<Value, String> {
    if window.label() != "main" {
        return Err("请从主窗口登录".into());
    }
    let _root = normalize_root(&directory)?;
    if !username.is_empty() && !username.bytes().all(|byte| byte.is_ascii_alphanumeric() || byte == b'_' || byte == b'-') {
        return Err("账号只能包含字母、数字、下划线和短横线".into());
    }
    if register {
        if password.len() < 8 || password.len() > 64 || password.bytes().any(|byte| byte.is_ascii_whitespace()) {
            return Err("密码需 8~64 位且不含空格".into());
        }
        let response = client()?
            .post(api_url("", "/api/account/register"))
            .json(&json!({ "username": username, "password": password }))
            .send()
            .await
            .map_err(|_| "无法连接账号服务，请确认服务端已启动".to_string())?;
        let status = response.status();
        if status != reqwest::StatusCode::CREATED {
            let message = response.json::<Value>().await.ok()
                .and_then(|value| value.get("error").and_then(Value::as_str).map(str::to_owned))
                .unwrap_or_else(|| format!("注册失败（HTTP {}）", status));
            return Err(message);
        }
    }
    let response = client()?
        .post(api_url("", "/api/account/login"))
        .json(&json!({ "username": username, "password": password }))
        .send()
        .await
        .map_err(|_| "无法连接账号服务，请确认服务端已启动".to_string())?;
    let status = response.status();
    if status != reqwest::StatusCode::OK {
        let message = response.json::<Value>().await.ok()
            .and_then(|value| value.get("error").and_then(Value::as_str).map(str::to_owned))
            .unwrap_or_else(|| format!("登录失败（HTTP {}）", status));
        return Err(message);
    }
    let value: Value = response.json().await.map_err(|_| "账号服务返回的数据无法识别".to_string())?;
    let ticket = value.get("ticket").and_then(Value::as_str).unwrap_or("");
    if ticket.len() != 32 || !ticket.bytes().all(|byte| byte.is_ascii_hexdigit()) {
        return Err("账号服务返回的登录票据无效".into());
    }
    Ok(json!({ "ticket": ticket, "username": value.get("username").and_then(Value::as_str).unwrap_or(&username) }))
}

#[tauri::command]
pub async fn launch_game(
    window: tauri::WebviewWindow,
    directory: String,
    username: String,
    ticket: String,
) -> Result<(), String> {
    if window.label() != "main" {
        return Err("请从主窗口启动游戏".into());
    }
    let root = normalize_root(&directory)?;
    let exe = root.join("DFO.exe");
    if !exe.is_file() {
        return Err("客户端目录缺少 DFO.exe".into());
    }
    if ticket.len() != 32 || !ticket.bytes().all(|byte| byte.is_ascii_hexdigit()) {
        return Err("登录票据无效，请重新登录".into());
    }
    let host_name = game_host("192.168.1.2");
    let host_ip: std::net::IpAddr = host_name.parse().map_err(|_| "游戏连接地址无效")?;
    if !host_ip.is_ipv4() {
        return Err("游戏连接地址必须是 IPv4".into());
    }
    let payload = format!(
        "3?{}?{}?{}?{}?0?0?30?0?0?0",
        host_name,
        game_port(),
        username,
        ticket
    );
    // 与旧版一致：不设 CREATE_NO_WINDOW，也不在 Rust 侧持有子进程句柄。
    // spawn 出的 Child 默认不 kill_on_drop，drop 即等价于 Go 的 Process.Release。
    let mut command = Command::new(exe);
    command.arg(payload).current_dir(&root).stdin(Stdio::null());
    command.spawn().map_err(|error| format!("启动游戏客户端失败：{}", error))?;
    Ok(())
}

/// 扫描本机 DFO.exe 进程。用 tasklist 的 CSV 输出取第二列 PID；
/// 参数直接传给 CreateProcess，不受 Git Bash 对 /FI 的路径改写影响。
fn client_pids() -> Vec<u32> {
    let output = std::process::Command::new("tasklist")
        .args(["/FO", "CSV", "/NH", "/FI", "IMAGENAME eq DFO.exe"])
        .creation_flags(0x08000000)
        .output();
    match output {
        Ok(output) => String::from_utf8_lossy(&output.stdout)
            .lines()
            .filter_map(|line| {
                line.split(',')
                    .nth(1)
                    .and_then(|value| value.trim_matches('"').parse::<u32>().ok())
            })
            .collect(),
        Err(_) => Vec::new(),
    }
}

#[tauri::command]
pub async fn game_status() -> Result<Value, String> {
    let pids = client_pids();
    Ok(json!({ "running": !pids.is_empty(), "pids": pids }))
}

#[tauri::command]
pub async fn stop_game() -> Result<(), String> {
    for pid in client_pids() {
        let status = std::process::Command::new("taskkill")
            .args(["/PID", &pid.to_string(), "/F", "/T"])
            .creation_flags(0x08000000)
            .status()
            .map_err(|error| format!("结束游戏客户端失败：{}", error))?;
        if !status.success() {
            return Err(format!("结束游戏客户端 PID {} 失败", pid));
        }
    }
    Ok(())
}

pub async fn shutdown(host: tauri::State<'_, GameHost>) {
    if let Some(mut child) = host.0.lock().await.take() {
        let _ = child.kill().await;
    }
}

#[cfg(test)]
mod tests {
    use super::{account_health_url, api_url, game_host};

    #[test]
    fn empty_host_falls_back_to_lan_address() {
        assert_eq!(game_host(""), "192.168.1.2");
        assert_eq!(game_host("10.0.0.5"), "10.0.0.5");
    }

    #[test]
    fn account_endpoints_use_port_7301() {
        assert_eq!(account_health_url(""), "http://192.168.1.2:7301/api/healthz");
        assert_eq!(api_url("", "/api/account/login"), "http://192.168.1.2:7301/api/account/login");
    }
}

