package remote

import "strings"

// Page 是手机网页。2026-12-05 改版：对齐原生壳新设计语言
// （docs/design/2026-12-05-native-redesign）——石墨底 + 曦金 #d9a441、
// 矢量 SVG 图标、移动端大字号排版；配对页强调「数据不出内网」。
// 功能与安全边界一字不动：白名单四动作、台账提示、配对流程照旧；
// 未做的能力（屏幕/文件/终端）零控件。JS 逻辑与元素 id 与上一版完全一致。
// authed=false 出配对页，true 出控制页；hint 追加在配对页的提示区。
func Page(authed bool, hint string) string {
	const css = `*{box-sizing:border-box;margin:0;padding:0}
body{font:16px/1.6 -apple-system,"PingFang SC","Microsoft YaHei",sans-serif;background:#1D1F23;color:#E7EAEE;padding:22px 18px 30px}
.top{display:flex;align-items:center;gap:10px;margin-bottom:2px}
.logo{width:34px;height:34px;border-radius:9px;background:rgba(217,164,65,.12);border:1px solid rgba(217,164,65,.35);display:flex;align-items:center;justify-content:center;color:#D9A441;flex:none}
.logo svg{width:19px;height:19px;stroke:currentColor;fill:none;stroke-width:1.7;stroke-linecap:round;stroke-linejoin:round}
.top b{font-size:16px;font-weight:600;letter-spacing:.2px}
.top span{margin-left:auto;font-size:11px;color:#6C7280;font-family:ui-monospace,Menlo,monospace}
h1{font-size:26px;font-weight:700;line-height:1.3;margin:18px 0 4px}
p.sub{color:#9BA1AC;font-size:14px;margin:0 0 18px}
.card{background:#26282E;border:1px solid rgba(255,255,255,.08);border-radius:10px;padding:16px;margin-bottom:12px}
.k{display:flex;align-items:center;gap:7px;color:#9BA1AC;font-size:12.5px}
.k svg{width:15px;height:15px;stroke:currentColor;fill:none;stroke-width:1.7;stroke-linecap:round;stroke-linejoin:round}
.v{font-size:26px;font-weight:700;font-variant-numeric:tabular-nums;margin-top:4px;line-height:1.25}
.grid{display:grid;grid-template-columns:1fr 1fr;gap:10px}
.sec{display:flex;align-items:center;gap:8px;color:#D9A441;font-size:13px;font-weight:600;margin:22px 0 10px}
.sec svg{width:16px;height:16px;stroke:currentColor;fill:none;stroke-width:1.7;stroke-linecap:round;stroke-linejoin:round}
button{width:100%;display:flex;align-items:center;gap:11px;padding:15px 16px;border-radius:10px;border:1px solid rgba(255,255,255,.14);background:#2C2E33;color:#E7EAEE;font-size:16px;font-weight:600;font-family:inherit;margin-bottom:10px}
button svg{width:18px;height:18px;stroke:currentColor;fill:none;stroke-width:1.7;stroke-linecap:round;stroke-linejoin:round;flex:none}
button span{flex:1;text-align:left}
button:active{filter:brightness(1.18)}
button.pri{background:#D9A441;border-color:transparent;color:#1D1F23}
button.warn{background:transparent;border-color:rgba(194,91,78,.55);color:#C25B4E}
input{width:100%;padding:16px;border-radius:10px;border:1px solid rgba(255,255,255,.14);background:rgba(0,0,0,.28);color:#E7EAEE;font-size:30px;font-weight:600;font-family:ui-monospace,Menlo,monospace;letter-spacing:8px;text-align:center;outline:none}
input:focus{border-color:#D9A441}
.hint{display:flex;align-items:flex-start;gap:7px;color:#9BA1AC;font-size:12.5px;line-height:1.7;margin-top:12px}
.hint svg{width:14px;height:14px;stroke:currentColor;fill:none;stroke-width:1.7;stroke-linecap:round;stroke-linejoin:round;flex:none;margin-top:3px}
.shield{display:flex;align-items:flex-start;gap:10px;background:rgba(61,158,107,.09);border:1px solid rgba(61,158,107,.3);border-radius:10px;padding:12px 14px;margin-top:14px}
.shield svg{width:17px;height:17px;stroke:#3D9E6B;fill:none;stroke-width:1.7;stroke-linecap:round;stroke-linejoin:round;flex:none;margin-top:2px}
.shield b{display:block;font-size:13px;color:#3D9E6B;margin-bottom:2px}
.shield p{font-size:12.5px;color:#9BA1AC;line-height:1.7}
code{color:#D9A441;font-family:ui-monospace,Menlo,monospace}`
	if !authed {
		hintPart := ""
		if strings.TrimSpace(hint) != "" {
			hintPart = `<div class="hint"><svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><path d="M12 8v4m0 4h.01"/></svg><span>` + htmlEscape(hint) + `</span></div>`
		}
		return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<title>昱弘管家 · 配对</title><style>` + css + `</style></head><body>
<div class="top"><div class="logo"><svg viewBox="0 0 24 24"><path d="M12 3l7 3v6c0 4.5-3 7.5-7 9-4-1.5-7-4.5-7-9V6z"/></svg></div><b>昱弘管家</b><span>LAN</span></div>
<h1>连上这台电脑</h1><p class="sub">在电脑的「远程助手」页看 6 位配对码，输在这里。</p>
<div class="card"><form method="post" action="/api/login">
<input name="code" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" placeholder="000000" autofocus autocomplete="one-time-code">
<div style="height:12px"></div><button class="pri" type="submit"><svg viewBox="0 0 24 24"><path d="M5 12h14M13 6l6 6-6 6"/></svg><span>连上</span></button></form>` +
			hintPart + `
<div class="hint"><svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><path d="M12 8v4m0 4h.01"/></svg><span>只在这台电脑所在的局域网里有效；电脑关了服务就连不上。</span></div></div>
<div class="shield"><svg viewBox="0 0 24 24"><path d="M12 3l7 3v6c0 4.5-3 7.5-7 9-4-1.5-7-4.5-7-9V6z"/><path d="M9 12l2 2 4-4"/></svg>
<div><b>数据不出内网</b><p>不注册账号、不上云、不中转：手机与电脑在同一路由器下直连，配对码是唯一入口；连错 5 次自动停服。</p></div></div>
</body></html>`
	}
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<title>昱弘管家 · 手机端</title><style>` + css + `</style></head><body>
<div class="top"><div class="logo"><svg viewBox="0 0 24 24"><path d="M12 3l7 3v6c0 4.5-3 7.5-7 9-4-1.5-7-4.5-7-9V6z"/></svg></div><b>昱弘管家</b><span>LAN</span></div>
<h1>这台电脑</h1><p class="sub" id="host">正在读…</p>
<div class="grid">
<div class="card"><div class="k"><svg viewBox="0 0 24 24"><rect x="7" y="7" width="10" height="10" rx="2"/><path d="M12 3v4M12 17v4M3 12h4M17 12h4"/></svg>CPU</div><div class="v" id="cpu">—</div></div>
<div class="card"><div class="k"><svg viewBox="0 0 24 24"><rect x="4" y="5" width="16" height="14" rx="2"/><path d="M8 10h8M8 14h5"/></svg>内存</div><div class="v" id="mem">—</div></div>
<div class="card"><div class="k"><svg viewBox="0 0 24 24"><path d="M3 12h4l2-5 3 10 2-5h7"/></svg>下行</div><div class="v" id="dn">—</div></div>
<div class="card"><div class="k"><svg viewBox="0 0 24 24"><rect x="4" y="4" width="16" height="16" rx="2"/><path d="M9 15V9m4 6v-4m4 4v-2"/></svg>磁盘剩余</div><div class="v" id="dk">—</div></div>
</div>
<div class="card"><div class="k"><svg viewBox="0 0 24 24"><path d="M12 20s-7-4.5-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.5-7 10-7 10z"/></svg>现在守着什么</div><div class="v" id="guard" style="font-size:17px;line-height:1.5">—</div></div>
<div class="sec"><svg viewBox="0 0 24 24"><path d="M13 2 5 13h5l-1 9 8-11h-5z"/></svg>远程动作 · 全部入台账</div>
<button class="pri" onclick="act('boost')"><svg viewBox="0 0 24 24"><path d="M13 2 5 13h5l-1 9 8-11h-5z"/></svg><span>一键加速（收残留进程）</span></button>
<button onclick="act('lid-on')"><svg viewBox="0 0 24 24"><path d="M20 14.5A8.5 8.5 0 0 1 9.5 4 8.5 8.5 0 1 0 20 14.5z"/></svg><span>合盖不断网 4 小时</span></button>
<button onclick="act('keep-on')"><svg viewBox="0 0 24 24"><rect x="3" y="5" width="18" height="12" rx="2"/><path d="M9 21h6"/></svg><span>屏幕常亮</span></button>
<button class="warn" onclick="act('all-off')"><svg viewBox="0 0 24 24"><path d="M9 14 4 9l5-5"/><path d="M4 9h11a5 5 0 0 1 0 10h-3"/></svg><span>全部撤销</span></button>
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
