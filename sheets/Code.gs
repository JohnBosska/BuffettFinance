/** @OnlyCurrentDoc */
function onOpen() {
  SpreadsheetApp.getUi().createMenu('BuffettFinance')
    .addItem('Подключить демо', 'connectDemo')
    .addItem('Войти по JWT', 'connectToken')
    .addItem('Сменить адрес Gateway', 'changeGateway')
    .addSeparator().addItem('Отправить строку', 'sendRow')
    .addItem('Обновить отчёт', 'report')
    .addToUi();
}

function prompt_(label) {
  const ui = SpreadsheetApp.getUi();
  const r = ui.prompt(label, ui.ButtonSet.OK_CANCEL);
  if (r.getSelectedButton() !== ui.Button.OK || !r.getResponseText().trim()) throw Error('Ввод отменён');
  return r.getResponseText().trim();
}

function connectDemo() { connect_(true); }
function connectToken() { connect_(false); }

function gateway_() {
  const url = prompt_('Проверенный HTTPS-адрес вашего Gateway без /api').replace(/\/$/, '');
  if (!/^https:\/\/[a-z0-9.-]+(:\d+)?$/i.test(url)) throw Error('Проверьте адрес');
  return url;
}

function changeGateway() {
  const props = PropertiesService.getUserProperties();
  const token = props.getProperty('token');
  if (!token) throw Error('Сначала войдите в систему');
  const url = gateway_();
  request_(url + '/api/budgets', token);
  props.setProperty('url', url);
  SpreadsheetApp.getActive().toast('Адрес обновлён');
}

function connect_(demo) {
  const url = gateway_();
  const token = demo ? request_(url + '/auth/register', '', {
    login: 'sheet_' + Utilities.getUuid(), password: Utilities.getUuid()
  }).token : prompt_('JWT без Bearer');
  request_(url + '/api/budgets', token);
  PropertiesService.getUserProperties().setProperties({url, token});
  SpreadsheetApp.getActive().toast('Подключено');
}

function request_(url, token, body) {
  const options = {method: body ? 'post' : 'get', muteHttpExceptions: true,
    followRedirects: false, headers: token ? {Authorization: 'Bearer ' + token} : {}};
  if (body) {
    options.contentType = 'application/json';
    options.payload = JSON.stringify(body);
  }
  // A failed POST may already have committed. Retry only reads.
  let r;
  for (let attempt = 0; ; attempt++) {
    const retry = !body && attempt < 3;
    try {
      r = UrlFetchApp.fetch(url, options);
      if (!retry || ![429, 502, 503, 504].includes(r.getResponseCode())) break;
    } catch (err) {
      if (!retry) throw err;
    }
    Utilities.sleep(1000 * Math.pow(2, attempt));
  }
  let data;
  try { data = JSON.parse(r.getContentText()); }
  catch (err) { throw Error('Gateway не вернул JSON. Проверьте адрес туннеля. HTTP ' + r.getResponseCode()); }
  if (r.getResponseCode() === 401) throw Error('Проверьте JWT или выполните вход заново');
  if (r.getResponseCode() >= 300) throw Error(data.error || 'Ошибка API');
  return data;
}

function api_(path, body) {
  const p = PropertiesService.getUserProperties().getProperties();
  if (!p.token) throw Error('Сначала подключите Gateway');
  return request_(p.url + '/api/' + path, p.token, body);
}

function date_(value) {
  const s = value instanceof Date ? Utilities.formatDate(value, SpreadsheetApp.getActive().getSpreadsheetTimeZone(), 'yyyy-MM-dd') : String(value);
  if (!/^\d{4}-\d{2}-\d{2}$/.test(s)) throw Error('Ожидается дата ГГГГ-ММ-ДД');
  return s;
}

function sendRow() {
  const lock = LockService.getDocumentLock();
  lock.waitLock(5000);
  try {
    const sheet = SpreadsheetApp.getActiveSheet();
    const row = sheet.getActiveCell().getRow();
    const budget = sheet.getName() === 'Бюджеты';
    if (row < 2 || (!budget && sheet.getName() !== 'Расходы')) throw Error('Выберите строку бюджета или расхода');
    const status = sheet.getRange(row, budget ? 3 : 5);
    if (!budget && status.getValue()) throw Error('Строка уже отправлена');
    const v = sheet.getRange(row, 1, 1, 4).getValues()[0];
    const category = String(v[budget ? 0 : 1]).trim();
    const amount = Math.round(Number(v[budget ? 1 : 2]) * 100);
    if (!category || !Number.isSafeInteger(amount) || amount <= 0) throw Error('Проверьте категорию и сумму');
    if (budget) api_('budgets', {category, amount});
    else api_('transactions', {date:date_(v[0]), category, amount, description:String(v[3])});
    status.setValue('Сохранено');
    SpreadsheetApp.flush();
  } finally { lock.releaseLock(); }
}

function report() {
  const sheet = SpreadsheetApp.getActive().getSheetByName('Отчёт');
  const [from, to] = sheet.getRange('A2:B2').getValues()[0].map(date_);
  const data = api_('reports/summary?from=' + from + '&to=' + to);
  const rows = Object.entries(data.by_category).map(([key, amount]) => [
    "'" + key, amount / 100, Object.prototype.hasOwnProperty.call(data.budget_percent,key) ? data.budget_percent[key]/100 : ''
  ]);
  rows.push(['Итого', data.total / 100, '']);
  if (rows.length+4 > sheet.getMaxRows()) sheet.insertRowsAfter(sheet.getMaxRows(), rows.length+4-sheet.getMaxRows());
  sheet.getRange('A5:C').clearContent();
  sheet.getRange(5,1,rows.length,3).setValues(rows);
  sheet.getRange(5,2,rows.length,1).setNumberFormat('#,##0.00');
  sheet.getRange(5,3,rows.length,1).setNumberFormat('0.00%');
}

// Optional setup for an empty copy. Never overwrite existing sheets.
function setup() {
  const book = SpreadsheetApp.getActive();
  const tabs = [
    ['Бюджеты',['Категория','Лимит на месяц, ₽','Статус'],['Продукты',3000,'']],
    ['Расходы',['Дата','Категория','Сумма, ₽','Описание','Статус'],['2026-12-14','Продукты',450,'Покупки','']],
    ['Отчёт',['Начало периода','Конец периода'],['2026-12-01','2026-12-31']]
  ];
  for (const [name,header,row] of tabs) {
    if (book.getSheetByName(name)) continue;
    const sheet = book.insertSheet(name);
    sheet.getRange(1,1,2,header.length).setValues([header,row]);
    sheet.setColumnWidths(1,5,175);
    sheet.setFrozenRows(1);
    sheet.getRange(1,1,1,header.length).setFontWeight('bold').setBackground('#e8edf0');
    if (name === 'Отчёт') sheet.getRange('A4:C4').setValues([['Категория','Расходы, ₽','Доля бюджета']]).setFontWeight('bold').setBackground('#e8edf0');
  }
  onOpen();
}
