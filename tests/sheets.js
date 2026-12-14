// Execute the Apps Script against a real Gateway with an in-memory sheet adapter.
const vm = require('node:vm'), fs = require('node:fs'), assert = require('node:assert/strict');
const {execFileSync} = require('node:child_process');
const url = process.env.BASE_URL || 'http://127.0.0.1:8080';
let active, output;
const data = {'Бюджеты':['Продукты',3000], 'Расходы':['2026-12-14','Продукты',450,'Покупки'], 'Отчёт':['2026-12-01','2026-12-31']};
const sheet = {
  getName:()=>active, getActiveCell:()=>({getRow:()=>2}), getMaxRows:()=>1000,
  getRange:()=>({getValues:()=>[data[active]],getValue:()=>'',setValue:()=>{},clearContent:()=>{},setValues:r=>{output=r},setNumberFormat:()=>{}})
};
const props = {url};
const ctx = vm.createContext({
  SpreadsheetApp:{getActiveSheet:()=>sheet,flush:()=>{},getActive:()=>({getSheetByName:()=>sheet})},
  PropertiesService:{getUserProperties:()=>({getProperties:()=>props})},
  LockService:{getDocumentLock:()=>({waitLock:()=>{},releaseLock:()=>{}})},
  UrlFetchApp:{fetch:(path,opt)=>{
    const args=['-fsS',path,'-H','Content-Type: application/json'];
    if(opt.payload) args.push('-d',opt.payload);
    if(opt.headers.Authorization) args.push('-H','Authorization: '+opt.headers.Authorization);
    const text=execFileSync('curl',args).toString();
    return {getContentText:()=>text,getResponseCode:()=>200};
  }}
});
vm.runInContext(fs.readFileSync('sheets/Code.gs','utf8'),ctx);
props.token=ctx.request_(url+'/auth/register','',{login:'sheet_'+Date.now(),password:require('node:crypto').randomUUID()}).token;
active='Бюджеты';ctx.sendRow();
active='Расходы';ctx.sendRow();
active='Отчёт';ctx.report();
assert.equal(output[0][1],450);
assert.equal(output[0][2],0.15);
assert.equal(output[1][1],450);
console.log(output);
const waits = [];
ctx.Utilities = {sleep: ms => waits.push(ms)};
let attempts = 0;
ctx.UrlFetchApp.fetch = () => {
  attempts++;
  if (attempts === 1) throw Error('temporary failure');
  return {getResponseCode:()=>attempts===2?503:200,getContentText:()=>'{"ok":true}'};
};
assert.ok(ctx.request_(url,'').ok);
assert.deepEqual(waits,[1000,2000]);
attempts=0;
assert.throws(()=>ctx.request_(url,'',{}),/temporary failure/);
assert.equal(attempts,1);
ctx.UrlFetchApp.fetch = () => { attempts++; throw Error('offline'); };
attempts=0;
assert.throws(()=>ctx.request_(url,''),/offline/);
assert.equal(attempts,4);
console.log('PASS bounded GET retries and single POST');
let saved = 'unchanged';
ctx.PropertiesService.getUserProperties=()=>({getProperty:()=>props.token,setProperty:(_,v)=>saved=v});
ctx.gateway_=()=>'https://example.invalid';
ctx.SpreadsheetApp.getActive=()=>({toast:()=>{}});
ctx.UrlFetchApp.fetch=()=>({getResponseCode:()=>502,getContentText:()=>'<html>'});
assert.throws(()=>ctx.changeGateway(),/HTTP 502/);
assert.equal(saved,'unchanged');
ctx.UrlFetchApp.fetch=()=>({getResponseCode:()=>200,getContentText:()=>'[]'});
ctx.changeGateway();
assert.equal(saved,'https://example.invalid');
console.log('PASS Gateway change');
