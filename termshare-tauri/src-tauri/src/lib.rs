use std::sync::Mutex;
use tauri::{AppHandle, State};
use tauri_plugin_shell::ShellExt;
use tauri_plugin_shell::process::CommandChild;

// Holds the daemon child process so we can kill it on exit.
struct DaemonState(Mutex<Option<CommandChild>>);

/// Starts the termshare-daemon sidecar.
/// Returns the daemon WebSocket URL so the frontend can connect.
#[tauri::command]
async fn start_daemon(app: AppHandle, state: State<'_, DaemonState>) -> Result<String, String> {
    // If already running, return the URL immediately
    {
        let guard = state.0.lock().unwrap();
        if guard.is_some() {
            return Ok("ws://127.0.0.1:8932/ws".to_string());
        }
    }

    let sidecar_cmd = app
        .shell()
        .sidecar("termshare-daemon")
        .map_err(|e| format!("Failed to find sidecar: {e}"))?;

    let (mut _rx, child) = sidecar_cmd
        .spawn()
        .map_err(|e| format!("Failed to spawn daemon: {e}"))?;

    *state.0.lock().unwrap() = Some(child);

    // Give the daemon a moment to bind its port
    tokio::time::sleep(tokio::time::Duration::from_millis(600)).await;

    Ok("ws://127.0.0.1:8932/ws".to_string())
}

/// Kills the daemon process.
#[tauri::command]
async fn stop_daemon(state: State<'_, DaemonState>) -> Result<(), String> {
    let mut guard = state.0.lock().unwrap();
    if let Some(child) = guard.take() {
        child.kill().map_err(|e| format!("Kill error: {e}"))?;
    }
    Ok(())
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_shell::init())
        .manage(DaemonState(Mutex::new(None)))
        .invoke_handler(tauri::generate_handler![start_daemon, stop_daemon])
        .on_window_event(|_window, event| {
            if let tauri::WindowEvent::CloseRequested { .. } = event {
                // daemon will be cleaned up by OS when app exits
            }
        })
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}
