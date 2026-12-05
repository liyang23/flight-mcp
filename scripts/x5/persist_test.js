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
    args: ['--ignore-certificate-errors','--disable-blink-features=AutomationControlled'],
    viewport: { width: 1440, height: 900 }, locale: 'zh-CN' });
  await ctx.addInitScript(() => { Object.defineProperty(navigator,'webdriver',{get:()=>undefined}); });
  const page = await ctx.pages()[0] || await ctx.newPage();
  const TARGET='https://sijipiao.fliggy.com/ie/flight_search_result.htm?tripType=0&depCity=BJS&arrCity=BKK&depCityName=%E5%8C%97%E4%BA%AC&arrCityName=%E6%9B%BC%E8%B0%B7&depDate=2026-12-05';
  await page.goto(TARGET, { waitUntil:'domcontentloaded', timeout:45000 });
  await page.waitForTimeout(10000);

  // 检查是否出现滑块验证
  const hasCaptcha = await page.evaluate(() => {
    const t = document.body.innerText || '';
    return /验证|滑块|拖动|安全/.test(t) || !!document.querySelector('[id*="captcha"],[class*="captcha"],[id*="nc_"]');
  });
  console.log('CAPTCHA PRESENT:', hasCaptcha);
  const cookies = await ctx.cookies();
  console.log('COOKIES:', cookies.map(c=>c.name).join(','));

  // 尝试直接 XHR 看是否通过
  const res = await page.evaluate(() => new Promise((resolve) => {
    const journey=[{depCityCode:"BJS",arrCityCode:"BKK",depCityName:"北京",arrCityName:"曼谷",depDate:"2026-12-05",selectedFlights:[]}];
    const p=new URLSearchParams({supportMultiTrip:"true",searchBy:"",childPassengerNum:"0",infantPassengerNum:"0",
      searchJourney:JSON.stringify(journey),tripType:"0",searchCabinType:"",searchMode:"0",b2g:"0",
      formNo:"",cardId:"",needMemberPrice:"true",controller:"1",callback:"jsonp_x"});
    const xhr=new XMLHttpRequest();
    xhr.open('GET','/ie/flight_search_result_poller.do?'+p.toString(),true);
    xhr.onload=()=>resolve({status:xhr.status, len:xhr.responseText.length, head:xhr.responseText.slice(0,1500)});
    xhr.onerror=()=>resolve({err:'xhr error'});
    xhr.timeout=20000; xhr.ontimeout=()=>resolve({err:'timeout'});
    xhr.send();
  }));
  console.log('XHR:', JSON.stringify(res).slice(0,2000));
  await page.screenshot({path: path.join(OUT_DIR, 'persist.png')});
  await ctx.close();
})();
