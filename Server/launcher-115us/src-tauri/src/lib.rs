use tauri::{Manager, WebviewUrl, WebviewWindow, WebviewWindowBuilder};

#[tauri::command]
async fn open_preferences(app: tauri::AppHandle) -> Result<(), String> {
    if let Some(window) = app.get_webview_window("preferences") {
        return if window.is_visible().map_err(|error| error.to_string())? {
            window.set_focus().map_err(|error| error.to_string())
        } else {
            Ok(())
        };
    }

    WebviewWindowBuilder::new(
        &app,
        "preferences",
        WebviewUrl::App("index.html#/preferences".into()),
    )
    .title("115US 设置")
    .inner_size(960.0, 680.0)
    .min_inner_size(640.0, 420.0)
    .visible(false)
    .transparent(true)
    .decorations(false)
    .center()
    .build()
    .map(|_| ())
    .map_err(|error| error.to_string())
}

#[tauri::command]
fn show_preferences(window: WebviewWindow) -> Result<(), String> {
    if window.label() != "preferences" {
        return Err("Unexpected settings window".into());
    }
    window.show().map_err(|error| error.to_string())?;
    window.set_focus().map_err(|error| error.to_string())
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .invoke_handler(tauri::generate_handler![open_preferences, show_preferences])
        .run(tauri::generate_context!())
        .expect("115US launcher failed to start");
}
