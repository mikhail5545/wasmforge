#[link(wasm_import_module = "wasmforge_http_v1")]
unsafe extern "C" {
    fn host_get_header(k_ptr: *const u8, k_size: u32, b_ptr: *mut u8, b_size: u32) -> u32;
    fn host_get_method(b_ptr: *mut u8, b_size: u32) -> u32;
    fn host_get_path(b_ptr: *mut u8, b_size: u32) -> u32;
    fn host_get_query_param(k_ptr: *const u8, k_size: u32, b_ptr: *mut u8, b_size: u32) -> u32;
    fn host_get_raw_query(b_ptr: *mut u8, b_size: u32) -> u32;
    fn host_send_response(status_code: u32, msg_ptr: *const u8, msg_size: u32);
    fn host_log(level: u32, msg_ptr: *const u8, msg_size: u32);
    fn host_set_header(k_ptr: *const u8, k_size: u32, v_ptr: *const u8, v_size: u32);
    fn host_get_json_config(b_ptr: *mut u8, b_size: u32) -> u32;
    fn host_auth_is_authenticated() -> u32;
    fn host_auth_subject(b_ptr: *mut u8, b_size: u32) -> u32;
    fn host_auth_claim(k_ptr: *const u8, k_size: u32, b_ptr: *mut u8, b_size: u32) -> u32;
}

pub const ABI_VERSION: &str = "wasmforge:http/v1";
pub const NOT_FOUND: u32 = 0xffff_ffff;
pub const INVALID_MEMORY: u32 = 0xffff_fffe;
pub const INVALID_ARGUMENT: u32 = 0xffff_fffd;

pub mod proxy {
    use super::*;

    #[derive(Clone, Copy)]
    pub enum LogLevel { DEBUG = 0, INFO = 1, WARN = 2, ERROR = 3 }

    fn get_string_from_host<F>(f: F) -> Option<String>
    where F: FnOnce(*mut u8, u32) -> u32 {
        let mut buf = [0u8; 4096];
        let wrote = f(buf.as_mut_ptr(), buf.len() as u32);
        if wrote >= INVALID_ARGUMENT { return None; }
        Some(String::from_utf8_lossy(&buf[..wrote as usize]).to_string())
    }

    fn get_string_by_key<F>(key: &str, f: F) -> Option<String>
    where F: FnOnce(*const u8, u32, *mut u8, u32) -> u32 {
        let mut buf = [0u8; 4096];
        let wrote = f(key.as_ptr(), key.len() as u32, buf.as_mut_ptr(), buf.len() as u32);
        if wrote >= INVALID_ARGUMENT { return None; }
        Some(String::from_utf8_lossy(&buf[..wrote as usize]).to_string())
    }

    pub fn get_header(key: &str) -> Option<String> { get_string_by_key(key, |kp, kl, bp, bl| unsafe { host_get_header(kp, kl, bp, bl) }) }
    pub fn get_method() -> Option<String> { get_string_from_host(|ptr, len| unsafe { host_get_method(ptr, len) }) }
    pub fn get_path() -> Option<String> { get_string_from_host(|ptr, len| unsafe { host_get_path(ptr, len) }) }
    pub fn get_query_param(key: &str) -> Option<String> { get_string_by_key(key, |kp, kl, bp, bl| unsafe { host_get_query_param(kp, kl, bp, bl) }) }
    pub fn get_raw_query() -> Option<String> { get_string_from_host(|ptr, len| unsafe { host_get_raw_query(ptr, len) }) }
    pub fn get_json_config() -> Option<String> { get_string_from_host(|ptr, len| unsafe { host_get_json_config(ptr, len) }) }
    pub fn is_authenticated() -> bool { unsafe { host_auth_is_authenticated() != 0 } }
    pub fn get_auth_subject() -> Option<String> { get_string_from_host(|ptr, len| unsafe { host_auth_subject(ptr, len) }) }
    pub fn get_auth_claim(key: &str) -> Option<String> { get_string_by_key(key, |kp, kl, bp, bl| unsafe { host_auth_claim(kp, kl, bp, bl) }) }
    pub fn set_header(key: &str, value: &str) { unsafe { host_set_header(key.as_ptr(), key.len() as u32, value.as_ptr(), value.len() as u32) } }
    pub fn send_response(status: u32, body: &str) { unsafe { host_send_response(status, body.as_ptr(), body.len() as u32) } }
    pub fn log(level: LogLevel, message: &str) { unsafe { host_log(level as u32, message.as_ptr(), message.len() as u32) } }
}

#[macro_export]
macro_rules! proxy_handler {
    ($handler:path) => {
        #[unsafe(no_mangle)]
        pub extern "C" fn on_request() { $handler(); }
    };
}
