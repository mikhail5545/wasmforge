#ifndef WASMFORGE_SDK_V1_H
#define WASMFORGE_SDK_V1_H

#include <cstdint>
#include <string>
#include <vector>

extern "C" {
uint32_t host_get_header(uint32_t, uint32_t, uint32_t, uint32_t) __attribute__((import_module("wasmforge_http_v1")));
uint32_t host_get_method(uint32_t, uint32_t) __attribute__((import_module("wasmforge_http_v1")));
uint32_t host_get_path(uint32_t, uint32_t) __attribute__((import_module("wasmforge_http_v1")));
uint32_t host_get_query_param(uint32_t, uint32_t, uint32_t, uint32_t) __attribute__((import_module("wasmforge_http_v1")));
uint32_t host_get_raw_query(uint32_t, uint32_t) __attribute__((import_module("wasmforge_http_v1")));
void host_send_response(uint32_t, uint32_t, uint32_t) __attribute__((import_module("wasmforge_http_v1")));
void host_log(uint32_t, uint32_t, uint32_t) __attribute__((import_module("wasmforge_http_v1")));
void host_set_header(uint32_t, uint32_t, uint32_t, uint32_t) __attribute__((import_module("wasmforge_http_v1")));
uint32_t host_get_json_config(uint32_t, uint32_t) __attribute__((import_module("wasmforge_http_v1")));
uint32_t host_auth_is_authenticated() __attribute__((import_module("wasmforge_http_v1")));
uint32_t host_auth_subject(uint32_t, uint32_t) __attribute__((import_module("wasmforge_http_v1")));
uint32_t host_auth_claim(uint32_t, uint32_t, uint32_t, uint32_t) __attribute__((import_module("wasmforge_http_v1")));
}

namespace WasmForge::V1 {
inline constexpr const char* ABI_VERSION = "wasmforge:http/v1";
inline constexpr uint32_t NOT_FOUND = 0xffffffff;
inline constexpr uint32_t INVALID_MEMORY = 0xfffffffe;
inline constexpr uint32_t INVALID_ARGUMENT = 0xfffffffd;

enum class LogLevel : uint32_t { Debug = 0, Info = 1, Warn = 2, Error = 3 };

inline std::string read(uint32_t (*function)(uint32_t, uint32_t)) {
    std::vector<char> buffer(4096);
    const auto wrote = function(reinterpret_cast<uintptr_t>(buffer.data()), buffer.size());
    return wrote >= INVALID_ARGUMENT ? std::string{} : std::string{buffer.data(), wrote};
}

inline std::string read_key(const std::string& key, uint32_t (*function)(uint32_t, uint32_t, uint32_t, uint32_t)) {
    std::vector<char> buffer(4096);
    const auto wrote = function(reinterpret_cast<uintptr_t>(key.data()), key.size(), reinterpret_cast<uintptr_t>(buffer.data()), buffer.size());
    return wrote >= INVALID_ARGUMENT ? std::string{} : std::string{buffer.data(), wrote};
}

inline std::string get_header(const std::string& key) { return read_key(key, host_get_header); }
inline std::string get_method() { return read(host_get_method); }
inline std::string get_path() { return read(host_get_path); }
inline std::string get_query_param(const std::string& key) { return read_key(key, host_get_query_param); }
inline std::string get_raw_query() { return read(host_get_raw_query); }
inline std::string get_json_config() { return read(host_get_json_config); }
inline bool is_authenticated() { return host_auth_is_authenticated() != 0; }
inline std::string get_auth_subject() { return read(host_auth_subject); }
inline std::string get_auth_claim(const std::string& key) { return read_key(key, host_auth_claim); }
inline void set_header(const std::string& key, const std::string& value) { host_set_header(reinterpret_cast<uintptr_t>(key.data()), key.size(), reinterpret_cast<uintptr_t>(value.data()), value.size()); }
inline void send_response(uint32_t status, const std::string& body) { host_send_response(status, reinterpret_cast<uintptr_t>(body.data()), body.size()); }
inline void log(LogLevel level, const std::string& message) { host_log(static_cast<uint32_t>(level), reinterpret_cast<uintptr_t>(message.data()), message.size()); }
}

namespace Proxy = WasmForge::V1;

#define PROXY_PLUGIN(handler) extern "C" __attribute__((visibility("default"))) void on_request() { handler(); }

#endif
