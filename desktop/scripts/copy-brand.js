'use strict';
/* 品牌资产同步：真源在仓库 assets/brand/，这里在 npm start 前拷一份进渲染端，
   让桌面端的球、标题栏、主窗图标用的都是正牌资产，不是 emoji 兜底。
   用 node 写不用 bash：将来 Windows 上开发也能跑。 */
const fs = require('fs');
const path = require('path');

const SRC = path.join(__dirname, '..', '..', 'assets', 'brand');
const DST = path.join(__dirname, '..', 'src', 'renderer', 'brand');

fs.mkdirSync(DST, { recursive: true });
for (const f of ['icon.png', 'lockup-color.png']) {
  const from = path.join(SRC, f);
  if (!fs.existsSync(from)) {
    console.error('[brand] 真源缺 ' + f + ' —— 不许拿 emoji 顶上，先补 assets/brand');
    process.exit(1);
  }
  fs.copyFileSync(from, path.join(DST, f));
  console.log('[brand] synced ' + f);
}
