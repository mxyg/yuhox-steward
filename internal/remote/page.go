package remote

import "strings"

// Page 是手机网页（与 node:http 那一版同一套视觉与交互，M3 后半段再做改版：
// 本批先把 Go 核心的服务端契约钉牢，页面只做等价搬家 + 台账提示）。
// authed=false 出配对页，true 出控制页；hint 追加在配对页的提示区。
func Page(authed bool, hint string) string {
	const css = `*{box-sizing:border-box}body{margin:0;font:15px/1.6 -apple-system,"PingFang SC",sans-serif;background:#0E1A2B;color:#E8EEF7;padding:18px}
h1{font-size:19px;margin:0 0 2px}p.sub{color:#8FA3BE;font-size:12.5px;margin:0 0 16px}
.card{background:#16263C;border:1px solid #22374F;border-radius:14px;padding:14px 16px;margin-bottom:12px}
.k{color:#8FA3BE;font-size:12px}.v{font-size:22px;font-weight:700;font-family:-apple-system}
.grid{display:grid;grid-template-columns:1fr 1fr;gap:10px}
button{width:100%;padding:13px;border-radius:12px;border:1px solid #2C4463;background:#1B2E47;color:#E8EEF7;font-size:15px;font-weight:600;margin-bottom:9px}
button.pri{background:#2C7BE5;border-color:#2C7BE5}button.warn{background:#8A4A0B;border-color:#8A4A0B}
input{width:100%;padding:14px;border-radius:12px;border:1px solid #2C4463;background:#0B1626;color:#fff;font-size:22px;letter-spacing:6px;text-align:center}
.hint{color:#8FA3BE;font-size:12px;margin-top:8px}code{color:#F0B55C}`
	if !authed {
		hintPart := ""
		if strings.TrimSpace(hint) != "" {
			hintPart = `<p class="hint">` + htmlEscape(hint) + `</p>`
		}
		return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>昱弘管家 · 配对</title><style>` + css + `</style></head><body>
<h1>连上这台电脑</h1><p class="sub">在电脑的「远程助手」页看 6 位配对码，输在这里。</p>
<div class="card"><form method="post" action="/api/login">
<input name="code" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" placeholder="000000" autofocus>
<div style="height:12px"></div><button class="pri" type="submit">连上</button></form>` +
			hintPart + `
<div class="hint">只在这台电脑所在的局域网里有效；电脑关了服务就连不上。</div></div></body></html>`
	}
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>昱弘管家 · 手机端</title><style>` + css + `</style></head><body>
<h1>这台电脑</h1><p class="sub" id="host">正在读…</p>
<div class="grid">
<div class="card"><div class="k">CPU</div><div class="v" id="cpu">—</div></div>
<div class="card"><div class="k">内存</div><div class="v" id="mem">—</div></div>
<div class="card"><div class="k">下行</div><div class="v" id="dn">—</div></div>
<div class="card"><div class="k">磁盘剩余</div><div class="v" id="dk">—</div></div>
</div>
<div class="card"><div class="k">现在守着什么</div><div class="v" id="guard" style="font-size:16px">—</div></div>
<button class="pri" onclick="act('boost')">⚡ 一键加速（收残留进程）</button>
<button onclick="act('lid-on')">🌙 合盖不断网 4 小时</button>
<button onclick="act('keep-on')">🖥️ 屏幕常亮</button>
<button class="warn" onclick="act('all-off')">↩︎ 全部撤销</button>
<div class="hint" id="msg">每一条都会在电脑的台账里留记录。</div>
<script>
async function pull(){
  try{
    const r=await fetch('/api/status',{cache:'no-store'});const d=await r.json();
    document.getElementById('host').textContent=(d.host||'')+' · '+(d.platform||'');
    document.getElementById('cpu').textContent=(d.cpu==null?'读不到':d.cpu+'%');
    document.getElementById('mem').textContent=(d.memPct==null?'读不到':d.memPct+'%');
    document.getElementById('dn').textContent=(d.net?d.net:'读不到');
    document.getElementById('dk').textContent=(d.diskFree==null?'读不到':d.diskFree+' GB');
    document.getElementById('guard').textContent=d.guard||'没在守护';
  }catch(e){document.getElementById('host').textContent='连不上了：'+e}
}
async function act(what){
  const m=document.getElementById('msg');m.textContent='正在办…';
  try{const r=await fetch('/api/action?do='+what,{method:'POST'});const d=await r.json();
    m.textContent=d.line||(d.ok?'办好了':'没办成');pull();
  }catch(e){m.textContent='没发出去：'+e}
}
pull();setInterval(pull,3000);
</script></body></html>`
}

// htmlEscape：hint 里会拼进"第几次连错"这类服务端文本，转义后再进 HTML。
func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;", "'", "&#39;")
	return r.Replace(s)
}
