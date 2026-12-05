// —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
// 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
const path = require('path');
const OUT_DIR = process.env.FZ_OUT_DIR || path.join(__dirname, 'out');
const COOKIE_FILE = process.env.FZ_COOKIE_FILE || '';
const PROFILE_DIR = process.env.FZ_PROFILE_DIR || path.join(OUT_DIR, 'profile');
const { chromium } = require('playwright');
const fs = require('fs');
(async () => {
  const ctx = await chromium.launchPersistentContext(PROFILE_DIR, {
    headless: false, channel: 'chrome',
    proxy: { server: 'http://127.0.0.1:8899' },
    args: ['--ignore-certificate-errors','--disable-blink-features=AutomationControlled','--window-position=0,0'],
    viewport: null, locale: 'zh-CN' });
  await ctx.addInitScript(() => { Object.defineProperty(navigator,'webdriver',{get:()=>undefined}); });
  const page = await ctx.pages()[0] || await ctx.newPage();
  const TARGET='https://sijipiao.fliggy.com/ie/flight_search_result.htm?tripType=0&depCity=BJS&arrCity=BKK&depCityName=%E5%8C%97%E4%BA%AC&arrCityName=%E6%9B%BC%E8%B0%B7&depDate=2026-12-05';
  await page.goto(TARGET, { waitUntil:'domcontentloaded', timeout:45000 });
  await page.waitForTimeout(9000);
  const info = await page.evaluate(() => ({
    url: location.href,
    hasCaptcha: !!document.querySelector('[id*="captcha"],[class*="captcha"],[id*="nc_"],[class*="punish"]'),
    bodyStart: (document.body.innerText||'').slice(0,300)
  }));
  console.log('INFO:', JSON.stringify(info,null,1));
  await page.screenshot({path: path.join(OUT_DIR, 'captcha_state.png')});
  // 等待人工操作（最多 3 分钟）
  console.log('等待人工完成滑块验证…');
  for (let i=0;i<36;i++){
    await page.waitForTimeout(5000);
    const t = await page.evaluate(()=>({u:location.href, b:(document.body.innerText||'').slice(0,200)}));
    if (!/验证|滑块|拖动/.test(t.b)) { console.log('验证页消失，URL=',t.u); break; }
  }
  const final = await page.evaluate(() => ({url:location.href, text:(document.body.innerText||'').slice(0,600)}));
  console.log('FINAL:', JSON.stringify(final,null,1));
  await page.screenshot({path: path.join(OUT_DIR, 'after_captcha.png'), fullPage:false});
  fs.writeFileSync(path.join(OUT_DIR, 'after_captcha.html'), await page.content());
  await ctx.close();
})();
