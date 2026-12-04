package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

const pluginStoreID = "doujie-oauth"
const resourcePrefix = "/v0/resource/plugins/" + pluginStoreID
const publicLogoBaseURL = "https://raw.githubusercontent.com/wangxiaoshuai136/doujie-oauth/refs/heads/main/assets/"

func resourceAssetURL(name string) string {
	switch name {
	case "logo.png", "doubao.png", "dola.png":
		return publicLogoBaseURL + name
	default:
		return ""
	}
}

//go:embed assets/logo.png
var logoPNG []byte

//go:embed assets/doubao.png
var doubaoPNG []byte

//go:embed assets/dola.png
var dolaPNG []byte

func handleManagementResource(req pluginapi.ManagementRequest) (pluginapi.ManagementResponse, error) {
	if req.Method != http.MethodGet {
		return pluginapi.ManagementResponse{
			StatusCode: http.StatusMethodNotAllowed,
			Headers:    http.Header{"Allow": {http.MethodGet}},
			Body:       []byte("method not allowed"),
		}, nil
	}
	return handleManagementGet(req)
}

func handleManagementGet(req pluginapi.ManagementRequest) (pluginapi.ManagementResponse, error) {
	contentType := "image/png"
	cacheControl := "public, max-age=86400"
	var body []byte
	switch {
	case req.Path == resourcePrefix+"/logo.png":
		body = logoPNG
	case req.Path == resourcePrefix+"/doubao.png":
		body = doubaoPNG
	case req.Path == resourcePrefix+"/dola.png":
		body = dolaPNG
	case req.Path == descriptorResourcePath:
		body = []byte(descriptorJSON)
		contentType = "application/json; charset=utf-8"
		cacheControl = "no-cache"
	case req.Path == resourcePrefix+"/imported.html":
		body = []byte(desktopImportedPage)
		contentType = "text/html; charset=utf-8"
		cacheControl = "no-store"
	case req.Path == resourcePrefix+"/account.html":
		body = []byte(browserAccountPage)
		contentType = "text/html; charset=utf-8"
		cacheControl = "no-store"
	default:
		return pluginapi.ManagementResponse{StatusCode: http.StatusNotFound, Body: []byte("not found")}, nil
	}
	return pluginapi.ManagementResponse{
		StatusCode: http.StatusOK,
		Headers: http.Header{
			"Content-Type":           {contentType},
			"Cache-Control":          {cacheControl},
			"X-Content-Type-Options": {"nosniff"},
		},
		Body: append([]byte(nil), body...),
	}, nil
}

// handleAccountLaunch 在受 CPA 管理密钥鉴权保护的路由下按签名 state 启动隔离登录浏览器。
func handleAccountLaunch(req pluginapi.ManagementRequest) pluginapi.ManagementResponse {
	headers := http.Header{
		"Content-Type":           {"application/json; charset=utf-8"},
		"Cache-Control":          {"no-store"},
		"X-Content-Type-Options": {"nosniff"},
		"Referrer-Policy":        {"no-referrer"},
	}
	var payload struct {
		State string `json:"state"`
	}
	if len(req.Body) > 0 {
		_ = json.Unmarshal(req.Body, &payload)
	}
	state := strings.TrimSpace(payload.State)
	if state == "" && req.Query != nil {
		state = strings.TrimSpace(req.Query.Get("state"))
	}
	if state == "" {
		body, _ := json.Marshal(map[string]any{"status": "error", "error": "缺少登录状态，请回到面板重新开始"})
		return pluginapi.ManagementResponse{StatusCode: http.StatusBadRequest, Headers: headers, Body: body}
	}
	if err := launchPendingBrowser(state); err != nil {
		body, _ := json.Marshal(map[string]any{"status": "error", "error": err.Error()})
		return pluginapi.ManagementResponse{StatusCode: http.StatusBadRequest, Headers: headers, Body: body}
	}
	body, _ := json.Marshal(map[string]any{"status": "ok"})
	return pluginapi.ManagementResponse{StatusCode: http.StatusOK, Headers: headers, Body: body}
}

const desktopImportedPage = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8">
<title>豆姐桌面端账号已导入</title>
<style>body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;background:#0f172a;color:#e2e8f0;display:flex;align-items:center;justify-content:center;height:100vh;margin:0}main{max-width:520px;padding:40px;border-radius:16px;background:#1e293b;box-shadow:0 20px 60px rgba(0,0,0,.4)}h1{font-size:22px;margin:0 0 12px}p{line-height:1.7;color:#94a3b8}code{color:#38bdf8}</style></head>
<body><main><h1>已从本地桌面端导入账号</h1>
<p>插件已读取本机桌面客户端的登录态并写入 CPA。可以关闭此页，回到面板查看额度卡。</p>
<p>如果没有看到账号，请确认桌面客户端已登录后重新点击该入口。</p></main></body></html>`

const browserAccountPage = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>豆姐账号登录</title>
<style>:root{color-scheme:dark}*{box-sizing:border-box}body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;background:#0f172a;color:#e2e8f0;margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:24px}main{width:min(560px,100%);background:#1e293b;border-radius:18px;padding:34px;box-shadow:0 24px 70px rgba(0,0,0,.45)}h1{font-size:24px;margin:0 0 12px}p{line-height:1.7;color:#94a3b8}.note{border-left:3px solid #38bdf8;background:#13233a;padding:12px 14px;border-radius:8px;color:#bae6fd}.small{font-size:13px;color:#64748b}form{margin-top:18px;padding:14px;border-radius:12px;background:#0f172a;border:1px solid #334155}label{display:block;font-size:13px;color:#94a3b8;margin-bottom:8px}.row{display:flex;gap:8px}input{flex:1;background:#1e293b;border:1px solid #334155;border-radius:10px;color:#e2e8f0;font-size:14px;padding:10px 12px}button{border:0;border-radius:10px;background:#2563eb;color:#fff;font-size:15px;padding:11px 18px;cursor:pointer}button.top-gap{margin-top:18px}button:disabled{background:#334155;color:#94a3b8;cursor:default}</style></head>
<body><main><h1>请在账号登录窗口完成登录</h1>
<p id="status">正在准备启动登录窗口…</p>
<div class="note">只支持手机号、密码或短信验证码登录，不会显示二维码。登录成功后 CPA 会自动读取该窗口的会话。</div>
<form id="auth" hidden>
  <label for="key">CPA 管理密钥（启动隔离浏览器需要管理接口鉴权）</label>
  <div class="row">
    <input id="key" type="password" placeholder="粘贴 CPA 管理密钥" required>
    <button type="submit">启动窗口</button>
  </div>
</form>
<button id="retry" class="top-gap" type="button" hidden>重新打开登录窗口</button>
<p class="small">此链接会在 5 分钟后失效；关闭本页不会中断已经打开的登录窗口。</p>
</main>
<script>
(function () {
  var KEY_NAMES = ['cli-proxy-auth', 'managementKey', 'management_key', 'management-key', 'cpa-management-key', 'secret-key'];
  var MANUAL_KEY_NAME = 'doujie.managementKey';
  var params = new URLSearchParams(location.search);
  var state = params.get('state') || '';
  var status = document.getElementById('status');
  var retry = document.getElementById('retry');
  var authForm = document.getElementById('auth');
  var keyInput = document.getElementById('key');

  function parseStoredKey(value) {
    if (!value) return '';
    var raw = String(value).trim();
    if (!raw) return '';
    var entry;
    try {
      entry = JSON.parse(raw);
    } catch (e) {
      return (raw.charAt(0) === '{' || raw.charAt(0) === '[') ? '' : raw;
    }
    if (typeof entry === 'string') return entry.trim();
    if (entry && typeof entry === 'object') {
      var nested = entry.state && entry.state.managementKey;
      var candidates = [nested, entry.managementKey, entry.management_key, entry.key, entry.token, entry.secret];
      for (var i = 0; i < candidates.length; i++) {
        if (typeof candidates[i] === 'string' && candidates[i].trim()) {
          return candidates[i].trim();
        }
      }
      return '';
    }
    return raw;
  }

  function readStoredKey() {
    try {
      var manual = sessionStorage.getItem(MANUAL_KEY_NAME);
      if (manual && manual.trim()) return manual.trim();
    } catch (_) {}
    var stores = [];
    try { stores.push(localStorage, sessionStorage); } catch (_) {}
    try {
      if (window.parent && window.parent !== window && window.parent.localStorage) {
        stores.push(window.parent.localStorage);
      }
    } catch (_) {}
    for (var s = 0; s < stores.length; s++) {
      for (var k = 0; k < KEY_NAMES.length; k++) {
        try {
          var parsed = parseStoredKey(stores[s].getItem(KEY_NAMES[k]));
          if (parsed) return parsed;
        } catch (_) {}
      }
    }
    return '';
  }

  function launch() {
    if (!state) {
      status.textContent = '缺少登录状态，请回到面板重新开始。';
      return;
    }
    var key = readStoredKey();
    if (!key) {
      retry.hidden = true;
      authForm.hidden = false;
      status.textContent = '请输入 CPA 管理密钥以启动隔离登录窗口。';
      return;
    }
    authForm.hidden = true;
    retry.hidden = true;
    status.textContent = '正在启动登录窗口…';
    fetch('/v0/management/doujie-oauth/account-launch', {
      method: 'POST',
      cache: 'no-store',
      headers: {
        'Content-Type': 'application/json',
        'Authorization': 'Bearer ' + key,
        'X-Management-Key': key
      },
      body: JSON.stringify({ state: state })
    })
      .then(function (resp) {
        return resp.text().then(function (text) {
          var data = {};
          try { data = text ? JSON.parse(text) : {}; } catch (_) {}
          return { status: resp.status, ok: resp.ok, data: data };
        });
      })
      .then(function (result) {
        if (result.status === 401 || result.status === 403) {
          try { sessionStorage.removeItem(MANUAL_KEY_NAME); } catch (_) {}
          authForm.hidden = false;
          status.textContent = '管理密钥无效或未授权，请重新输入 CPA 管理密钥。';
          return;
        }
        if (result.ok && result.data && result.data.status === 'ok') {
          status.textContent = '登录窗口已打开，请在其中使用手机号、密码或短信验证码完成登录。';
          return;
        }
        status.textContent = '启动失败：' + ((result.data && result.data.error) || ('HTTP ' + result.status));
        retry.hidden = false;
      })
      .catch(function (err) {
        status.textContent = '启动失败：' + err;
        retry.hidden = false;
      });
  }

  authForm.addEventListener('submit', function (event) {
    event.preventDefault();
    var val = keyInput.value.trim();
    if (!val) return;
    try { sessionStorage.setItem(MANUAL_KEY_NAME, val); } catch (_) {}
    keyInput.value = '';
    launch();
  });
  retry.addEventListener('click', launch);
  launch();
})();
</script>
</body></html>`
