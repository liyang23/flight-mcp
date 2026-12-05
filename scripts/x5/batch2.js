// —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
// 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
const path = require('path');
const OUT_DIR = process.env.FZ_OUT_DIR || path.join(__dirname, 'out');
const COOKIE_FILE = process.env.FZ_COOKIE_FILE || '';
const PROFILE_DIR = process.env.FZ_PROFILE_DIR || path.join(OUT_DIR, 'profile');
const { chromium } = require('playwright');
const fs = require('fs');
const UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36';
function buildUrl(dc,ac,dn,an,depDate){
  const j=[{depCityCode:dc,arrCityCode:ac,depCityName:encodeURIComponent(dn),arrCityName:encodeURIComponent(an),depDate,selectedFlights:[]}];
  const p=new URLSearchParams({_ksTS:`${Date.now()}_${Math.floor(Math.random()*9000+1000)}`,
    callback:'jsonp1',supportMultiTrip:'true',searchBy:'1281',childPassengerNum:'0',infantPassengerNum:'0',
    searchJourney:JSON.stringify(j),tripType:'0',searchCabinType:'0',agentId:'-1',controller:'1',
    searchMode:'0',b2g:'0',formNo:'-1',cardId:'',needMemberPrice:'true'});
  return 'https://sijipiao.fliggy.com/ie/flight_search_result_poller.do?'+p.toString();
}
(async()=>{
  const ck=JSON.parse(fs.readFileSync(COOKIE_FILE, 'utf8'));
  const browser=await chromium.launch({headless:true,channel:'chrome',
    args:['--ignore-certificate-errors','--disable-blink-features=AutomationControlled']});
  const ctx=await browser.newContext({userAgent:UA,viewport:{width:1440,height:900},
    ignoreHTTPSErrors:true,locale:'zh-CN',timezoneId:'Asia/Shanghai'});
  const cookies=[]; for(const [h,c] of Object.entries(ck)) for(const [n,v] of Object.entries(c))
    cookies.push({name:n,value:v,domain:h,path:'/',secure:true});
  await ctx.addCookies(cookies);
  const cases=[['BJS','BKK','北京','曼谷','2026-12-20'],['BJS','SEL','北京','首尔','2026-12-21'],
    ['CAN','DPS','广州','巴厘岛','2026-12-25'],['BJS','HKG','北京','中国香港','2026-12-20'],
    ['PVG','ICN','上海浦东','首尔仁川','2026-12-23'],['BJS','BKK','北京','曼谷','2026-12-25'],
    ['SZX','SIN','深圳','新加坡','2026-12-20'],['BJS','TYO','北京','东京','2026-12-20']];
  let ok=0,fail=0;
  for(const [dc,ac,dn,an,d] of cases){
    // 每次新建页面 + 访问结果页 -> 拿新凭证
    const page=await ctx.newPage();
    try{
      await page.goto(`https://sijipiao.fliggy.com/ie/flight_search_result.htm?tripType=0&depCity=${dc}&arrCity=${ac}&depCityName=${encodeURIComponent(dn)}&arrCityName=${encodeURIComponent(an)}&depDate=${d}&searchBy=1281`,
        {waitUntil:'domcontentloaded',timeout:60000});
      await page.waitForTimeout(4500);
      const resp=await ctx.request.get(buildUrl(dc,ac,dn,an,d),
        {headers:{Referer:'https://sijipiao.fliggy.com/ie/flight_search_result.htm'},timeout:40000});
      const t=await resp.text();
      if(t.startsWith('jsonp')){
        const b=t.slice(t.indexOf('(')+1,t.lastIndexOf(')'));
        const p=JSON.parse(b.replace(/([{,])(\d+):/g,'$1"$2":'));
        if(p.success===0){fail++;console.log(`FAIL ${dc}->${ac}: api ${p.err_code}`);}
        else{const fi=p.data.flightItems||[];const pr=fi.map(f=>f.totalAdultPrice/100);ok++;
          console.log(`OK   ${dc}->${ac} ${d}: ${fi.length}班 最低¥${Math.min(...pr).toFixed(0)}`);}
      } else {fail++;console.log(`FAIL ${dc}->${ac} ${d}: challenge len=${t.length}`);}
    }catch(e){fail++;console.log(`FAIL ${dc}->${ac}: EXC ${String(e).slice(0,60)}`);}
    finally{ await page.close().catch(()=>{}); }
    await new Promise(r=>setTimeout(r,2000));
  }
  console.log(`\n成功 ${ok}/${ok+fail}`);
  await browser.close();
})();
