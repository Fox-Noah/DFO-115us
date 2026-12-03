use reqwest::{redirect::Policy, Client, Url};
use serde_json::{json, Value};
use std::{collections::BTreeMap, path::PathBuf, process::Stdio, time::Duration};
use tauri::Emitter;
use tokio::{
    io::{AsyncBufReadExt, BufReader},
    process::{Child, Command},
    sync::Mutex,
    time::timeout,
};

#[derive(Default)]
pub struct GmHost(Mutex<Option<Session>>);

impl GmHost {
    pub async fn shutdown(&self) {
        if let Some(mut session) = self.0.lock().await.take() {
            let _ = session.process.kill().await;
        }
    }
}

struct Session {
    root: PathBuf,
    process: Child,
    endpoint: Url,
    token: String,
    client: Client,
}

fn endpoint_from_line(line: &str) -> Option<(Url, String)> {
    // 后台日志是 “DFO 115 GM 工具已启动：http://127.0.0.1:PORT/#TOKEN”，
    // 全角冒号紧贴 URL，split_whitespace 取不到，必须从 URL 起点截断。
    let start = line.find("http://127.0.0.1:")?;
    let raw = line[start..].split_whitespace().next()?;
    let mut url = Url::parse(raw).ok()?;
    let token = url.fragment().map(str::to_owned).or_else(|| {
        url.query_pairs()
            .find(|(key, _)| key == "token")
            .map(|(_, token)| token.into_owned())
    })?;
    if token.len() != 32 || !token.bytes().all(|byte| byte.is_ascii_hexdigit()) {
        return None;
    }
    url.set_fragment(None);
    url.set_query(None);
    Some((url, token))
}

// 只上报白名单阶段，绝不回传原始日志（就绪行含 token）。
fn boot_stage(line: &str) -> Option<(&'static str, u8)> {
    // 缓存命中时后台会先打印这两行；优先识别它们，避免把「复用缓存」
    // 显示成每次都在重新读取 PVF / 装载索引。
    if line.contains("正在准备GM原生物品目录") {
        Some(("正在检查 PVF 物品索引缓存", 10))
    } else if line.contains("原生物品清单缓存命中") {
        Some(("正在复用 PVF 物品清单缓存", 25))
    } else if line.contains("GM 物品索引缓存命中") {
        Some(("正在复用 GM 物品索引缓存", 55))
    } else if line.contains("SQLite 档") {
        Some(("正在装载存档配置", 70))
    } else if line.contains("GM原生目录") {
        Some(("物品索引已就绪", 80))
    } else if line.contains("DFO 115 GM 工具已启动") {
        Some(("GM 后台已就绪，正在连接", 95))
    } else {
        None
    }
}

impl Session {
    async fn start(root: PathBuf, window: &tauri::WebviewWindow) -> Result<Self, String> {
        let server = root.join("Server");
        let resources = root.join("DNF_Start_UI");
        let backend = ["gmtool-backend.next.exe", "gmtool-backend.exe"]
            .into_iter()
            .map(|name| resources.join(name))
            .find(|file| file.is_file())
            .ok_or("所选目录没有 115US GM 后台（DNF_Start_UI/gmtool-backend.exe）")?;
        let pvf = root.join("Script.pvf");
        let images = root.join("ImagePacks2");
        if !root.join("DFO.exe").is_file() || !pvf.is_file() || !images.is_dir() {
            return Err("所选目录缺少 DFO.exe、Script.pvf 或 ImagePacks2".into());
        }
        if !server
            .join("server/work/dfo-lan/runtime/storage/local.json")
            .is_file()
        {
            return Err("所选目录缺少 115US 存档配置".into());
        }
        let mut command = Command::new(backend);
        command
            .arg("-root")
            .arg(&server)
            .arg("-client-pvf")
            .arg(&pvf)
            .arg("-image-packs")
            .arg(&images)
            .arg("-listen")
            .arg("127.0.0.1:0")
            .arg("-open=false")
            .current_dir(&root)
            .stdin(Stdio::null())
            .stdout(Stdio::null())
            .stderr(Stdio::piped())
            .kill_on_drop(true);
        #[cfg(windows)]
        command.creation_flags(0x08000000);
        let mut process = command.spawn().map_err(|_| "无法启动 115US GM 后台")?;
        let stderr = match process.stderr.take() {
            Some(stderr) => stderr,
            None => {
                let _ = process.kill().await;
                return Err("无法读取 GM 后台状态".into());
            }
        };
        let mut lines = BufReader::new(stderr).lines();
        let ready = timeout(Duration::from_secs(180), async {
            let mut last = String::new();
            while let Some(line) = lines
                .next_line()
                .await
                .map_err(|_| "读取 GM 后台输出失败")?
            {
                if let Some((message, progress)) = boot_stage(&line) {
                    let _ = window.emit(
                        "gm-boot-progress",
                        json!({ "message": message, "progress": progress }),
                    );
                }
                if let Some(ready) = endpoint_from_line(&line) {
                    return Ok(ready);
                }
                if !line.trim().is_empty() && !line.contains("http://") && !line.contains("token") {
                    last = line;
                }
            }
            Err(if last.is_empty() {
                "GM 后台在就绪前退出".to_owned()
            } else {
                last
            })
        })
        .await;
        let (endpoint, token) = match ready {
            Ok(Ok(ready)) => ready,
            Ok(Err(error)) => {
                let _ = process.kill().await;
                return Err(error);
            }
            Err(_) => {
                let _ = process.kill().await;
                return Err("GM 后台初始化超时（已清理后台，请重试）".into());
            }
        };

        tauri::async_runtime::spawn(
            async move { while let Ok(Some(_)) = lines.next_line().await {} },
        );
        let client = match Client::builder()
            .no_proxy()
            .redirect(Policy::none())
            .connect_timeout(Duration::from_secs(3))
            .timeout(Duration::from_secs(180))
            .build()
        {
            Ok(client) => client,
            Err(_) => {
                let _ = process.kill().await;
                return Err("无法初始化 GM 连接".into());
            }
        };
        Ok(Self {
            root,
            process,
            endpoint,
            token,
            client,
        })
    }
}

#[tauri::command]
pub async fn gm_connect(
    window: tauri::WebviewWindow,
    host: tauri::State<'_, GmHost>,
    directory: String,
) -> Result<(), String> {
    if window.label() != "main" {
        return Err("请从主窗口打开 GM 工具".into());
    }
    if directory.trim().is_empty() {
        return Err("请先在启动器选择 DFO.exe".into());
    }
    let root = PathBuf::from(&directory)
        .canonicalize()
        .map_err(|_| "所选游戏目录不可用")?;
    // Win32 Go 和第三方工具都接受原始 DOS 路径，避免给子进程传扩展路径前缀。
    let root = match root.to_str() {
        Some(value) if value.starts_with(r"\\?\UNC\") => {
            PathBuf::from(format!(r"\\{}", &value[8..]))
        }
        Some(value) => value
            .strip_prefix(r"\\?\")
            .map(PathBuf::from)
            .unwrap_or(root),
        None => root,
    };
    let mut session = host.0.lock().await;
    if let Some(current) = session.as_mut() {
        if current.root == root && matches!(current.process.try_wait(), Ok(None)) {
            return Ok(());
        }
    }
    if let Some(mut previous) = session.take() {
        let _ = previous.process.kill().await;
    }
    *session = Some(Session::start(root, &window).await?);
    Ok(())
}

#[tauri::command]
pub async fn gm_request(
    window: tauri::WebviewWindow,
    host: tauri::State<'_, GmHost>,
    operation: String,
    query: BTreeMap<String, String>,
    body: Option<Value>,
) -> Result<Value, String> {
    if window.label() != "main" {
        return Err("请从主窗口打开 GM 工具".into());
    }
    let (path, keys, write): (&str, &[&str], bool) = match operation.as_str() {
        "overview" => ("/api/overview", &[], false),
        "characters" => ("/api/characters", &["account"], false),
        "character" => ("/api/character", &["id"], false),
        "snapshot" => ("/api/gm/snapshot", &["account", "character"], false),
        "vp" => ("/api/gm/vp", &[], false),
        "advancement" => ("/api/gm/advancement", &["account", "character"], false),
        "quests" => ("/api/gm/quests", &["account", "character", "q"], false),
        "materials" => ("/api/gm/materials", &["account", "character"], false),
        "mailbox" => ("/api/gm/mailbox", &["account", "character"], false),
        "items" => (
            "/api/items",
            &["kind", "q", "type", "slot", "limit", "offset", "rarity"],
            false,
        ),
        "history" => ("/api/history", &["account"], false),
        "catalog" => (
            "/api/avatar/catalog",
            &["preview_job", "q", "avatar_part", "page"],
            false,
        ),
        "sets" => ("/api/avatar/sets", &["preview_job", "q", "page"], false),
        "preview" => (
            "/api/appearance/preview",
            &["job", "action", "items", "account", "character"],
            false,
        ),
        "grant" => ("/api/grant", &[], true),
        "command" => ("/api/gm/command", &[], true),
        "level" => ("/api/gm/level", &[], true),
        _ => return Err("此版本不支持该 GM 操作".into()),
    };
    if query.keys().any(|key| !keys.contains(&key.as_str())) || write != body.is_some() {
        return Err("GM 请求参数不匹配".into());
    }
    let (client, mut endpoint, token) = {
        let mut guard = host.0.lock().await;
        let session = guard.as_mut().ok_or("请先启动本地 GM 后台")?;
        if !matches!(session.process.try_wait(), Ok(None)) {
            return Err("GM 后台已退出，请重新连接".into());
        }
        (
            session.client.clone(),
            session.endpoint.clone(),
            session.token.clone(),
        )
    };
    endpoint.set_path(path);
    let request = if let Some(value) = body {
        client.post(endpoint).json(&value)
    } else {
        client.get(endpoint)
    };
    let response = request
        .header("X-GM-Token", token)
        .query(&query)
        .send()
        .await
        .map_err(|error| {
            if error.is_timeout() {
                "GM 请求超时，请刷新状态后再操作"
            } else {
                "无法连接本地 GM 后台"
            }
        })?;
    let code = response.status();
    let value: Value = response
        .json()
        .await
        .map_err(|_| format!("GM 后台未返回有效结果（{code}）"))?;
    if !code.is_success() || value.get("ok") == Some(&Value::Bool(false)) {
        return Err(value
            .get("error")
            .and_then(Value::as_str)
            .unwrap_or("GM 操作失败")
            .into());
    }
    Ok(value)
}

#[cfg(test)]
mod tests {
    use super::endpoint_from_line;

    #[test]
    fn ready_line_with_fullwidth_colon() {
        let line = "2026/12/03 22:17:02 DFO 115 GM 工具已启动：http://127.0.0.1:61832/#9efa3b7c17014997878abfb10e9977be";
        let (url, token) = endpoint_from_line(line).expect("应解析就绪行");
        assert_eq!(url.as_str(), "http://127.0.0.1:61832/");
        assert_eq!(token, "9efa3b7c17014997878abfb10e9977be");
    }

    #[test]
    fn ready_line_with_query_token() {
        let line = "2026/12/03 22:17:02 DFO 115 GM 工具已启动：http://127.0.0.1:61832/?token=9efa3b7c17014997878abfb10e9977be";
        let (url, token) = endpoint_from_line(line).expect("应解析 query token");
        assert_eq!(url.as_str(), "http://127.0.0.1:61832/");
        assert_eq!(token, "9efa3b7c17014997878abfb10e9977be");
    }
}
