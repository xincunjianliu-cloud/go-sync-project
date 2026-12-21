// シナリオのスプレッドシートを「選んで書ける」形にするスクリプト。
//
// 使い方(最初の1回と、下の一覧を変えたとき):
//   1. シナリオのスプレッドシートを開き、メニューの「拡張機能」→「Apps Script」
//   2. 出てきた画面の中身を全部消して、このファイルの中身を全部貼り付けて保存(Ctrl+S)
//   3. 上の関数の選択が「setupScenarioSheet」になっているのを確かめて「実行」
//      (初回だけ「承認が必要です」と出るので、自分のアカウントを選んで許可する)
//   4. スプレッドシートに戻ると、各列がプルダウンで選べるようになっている
//
// やること(何回実行しても同じ結果になる):
//   - 見出しに text がある全タブに、足りない列(battle, title, wait など)を右端に足す
//   - phase / speaker / expression / side / bgm / background / wait をプルダウンにする
//   - 前の書き方(player1, 0, battle など)を言葉(史郎, 通常, 戦闘前 など)に置き換える
//   - 上の行と同じで書かなくてよい id・phase を消す(ゲームに入る中身は変わらない)
//   - 話す人ごとに行の色を分け、1行目を固定し、見出しに説明のメモを付ける
//
// 元に戻したいときは「ファイル」→「変更履歴」で実行前の版に戻せる。
//
// 下の一覧は tools/dialoguegen のテスト(TestSheetSetupScriptMatchesGame)で
// game.go の名前や assets/bgm の曲と照らし合わせている。

// 仲間(player1〜4の順)とボス(boss1〜4の順)の名前。game.go の PlayerNames / BossNames と同じにする
const PLAYERS = ['史郎', 'いのり', '慎二', '凛葉'];
const BOSSES = ['花子さん', '人体模型', 'ベートーヴェン', 'もう1人の僕'];
// プルダウンに出すほかの話し手(ここに無い名前も手で書ける)
const OTHER_SPEAKERS = ['ナレーション'];

const EXPRESSIONS = ['通常', '笑顔', '怒り', '驚き'];
const SIDES = ['左', '右', '真ん中'];
const STORY_PHASES = ['1回目', '2回目以降'];
const BOSS_PHASES = ['戦闘前', '撃破後', '下書き'];
const DRAFT = '下書き';

// 曲。( ) の中は説明で、ゲームには関係ない
const BGMS = [
  'talk_peaceful(穏やか)', 'talk_tense(緊迫)', 'talk_scary(不穏)', 'talk_sad(悲しい)',
  'field1(フィールド1)', 'field2(フィールド2)', 'field3(フィールド3)', 'field4(フィールド4)',
  'battle_normal(通常戦闘)', 'battle_boss(ボス戦)', 'battle_lastboss(ラスボス戦)',
  'title(タイトル)', 'ending(エンディング)', 'stop(曲を止める)',
];
// 背景。assets/images/backgrounds に画像を足したらここにも足す(無くても手で書ける)
const BACKGROUNDS = ['map(マップに戻す)', '黒背景'];
// 間(秒)。一覧に無い秒数も手で書ける(10秒まで)
const WAITS = ['0.5秒', '1秒', '1.5秒', '2秒', '3秒'];

const STORY_COLUMNS = ['id', 'phase', 'speaker', 'expression', 'text', 'bgm', 'side', 'background', 'battle', 'title', 'wait'];
const BOSS_COLUMNS = ['phase', 'speaker', 'expression', 'text', 'bgm', 'side', 'background', 'title', 'wait'];

const NOTES = {
  id: '会話のID。会話の最初の行だけ書けばよい(空欄は上の行と同じ)\n「下書き」と書くと、次のIDまでの行はゲームに入らない',
  phase: '空欄は上の行と同じ。\n通常タブ: 1回目 / 2回目以降\nボスタブ: 戦闘前 / 撃破後\n(ボスタブで「下書き」を選ぶと、次に戦闘前か撃破後を選ぶ行までゲームに入らない)',
  speaker: '話す人。空欄かナレーションはナレーション。\n一覧に無い名前を書くと、立ち絵なしの人物になる',
  expression: '表情。空欄は通常。前の行を引き継がない',
  text: 'セリフ。1行＝1ページ(最大2行)。改行したい所に / を書く',
  bgm: '曲を変えたい行にだけ選ぶ。空欄は前の曲が続く',
  side: '立ち絵の位置。空欄は今の位置のまま(最初から空欄なら左右に自動)\n位置を変えたい行で選び直すと、そのセリフから移動する\n真ん中: 1人で立つ。出てくると左右の人ははけ、ほかの人が話すと真ん中がはける',
  background: '背景を変えたい行にだけ選ぶ。空欄は前の背景が続く',
  battle: 'セリフの後に始まる戦闘の敵の名前(例: スライム1,スライム2)',
  title: '章のタイトルコール(例: 第二章/水底の都)',
  wait: 'この行のセリフの前に置く間(例: 1.5秒)。メッセージ欄が消えて、その秒数だけ何も起きない\n曲・背景の切り替えの後に入る(stop と同じ行なら無音の間)。text は空欄でもよい',
};

// 行の色(話す人ごと)
const PLAYER_COLORS = ['#dbeafe', '#fce7f3', '#dcfce7', '#ffedd5'];
const BOSS_COLOR = '#fee2e2';
const NARRATION_FONT = '#6b7280';

function setupScenarioSheet() {
  const done = [];
  for (const sheet of SpreadsheetApp.getActiveSpreadsheet().getSheets()) {
    if (headerOf(sheet).indexOf('text') < 0) continue;
    setupTab(sheet, sheet.getName().indexOf('boss_') === 0);
    done.push(sheet.getName());
  }
  SpreadsheetApp.getActiveSpreadsheet().toast('設定したタブ: ' + done.join(', '), 'シナリオ', 10);
}

function headerOf(sheet) {
  const lastCol = Math.max(sheet.getLastColumn(), 1);
  return sheet.getRange(1, 1, 1, lastCol).getValues()[0].map(v => String(v).trim().toLowerCase());
}

function setupTab(sheet, isBoss) {
  // 足りない列を右端に足す
  let header = headerOf(sheet);
  for (const name of isBoss ? BOSS_COLUMNS : STORY_COLUMNS) {
    if (header.indexOf(name) >= 0) continue;
    const col = lastHeaderColumn(header) + 1;
    if (col > sheet.getMaxColumns()) sheet.insertColumnAfter(sheet.getMaxColumns());
    sheet.getRange(1, col).setValue(name);
    header = headerOf(sheet);
  }

  const rows = Math.max(sheet.getMaxRows() - 1, 1);
  const col = name => header.indexOf(name) + 1; // 0 = 無い
  const body = name => sheet.getRange(2, col(name), rows, 1);

  // 前の書き方を言葉に置き換える
  const speakerCodes = {};
  PLAYERS.forEach((n, i) => { speakerCodes['player' + (i + 1)] = n; });
  BOSSES.forEach((n, i) => { speakerCodes['boss' + (i + 1)] = n; });
  const phaseCodes = isBoss ? { battle: '戦闘前', clear: '撃破後' } : { first: '1回目', repeat: '2回目以降' };
  const expressionCodes = { '0': '通常', '1': '笑顔', '2': '怒り', '3': '驚き' };
  const sideCodes = { '0': '左', '1': '右', '2': '真ん中' };
  replaceCodes(body('speaker'), speakerCodes);
  replaceCodes(body('phase'), phaseCodes);
  replaceCodes(body('expression'), expressionCodes);
  replaceCodes(body('side'), sideCodes);
  replaceCodes(body('bgm'), keyedLabels(BGMS));
  replaceCodes(body('background'), keyedLabels(BACKGROUNDS));
  clearRepeats(sheet, col, rows, isBoss);

  // プルダウン(strict = 一覧以外は入れられない)
  setList(body('phase'), isBoss ? BOSS_PHASES : STORY_PHASES, true);
  setList(body('speaker'), OTHER_SPEAKERS.concat(PLAYERS, BOSSES), false);
  setList(body('expression'), EXPRESSIONS, true);
  setList(body('side'), SIDES, true);
  setList(body('bgm'), BGMS, true);
  setList(body('background'), BACKGROUNDS, false);
  setList(body('wait'), WAITS, false);

  // 見た目
  const lastCol = lastHeaderColumn(header);
  sheet.setFrozenRows(1);
  sheet.getRange(1, 1, 1, lastCol).setFontWeight('bold').setBackground('#e5e7eb');
  for (const name of Object.keys(NOTES)) {
    if (col(name)) sheet.getRange(1, col(name)).setNote(NOTES[name]);
  }
  sheet.setColumnWidth(col('text'), 480);
  body('text').setWrap(true);

  // 話す人ごとの行の色
  const all = sheet.getRange(2, 1, rows, lastCol);
  const s = columnLetter(col('speaker'));
  const t = columnLetter(col('text'));
  const rules = [];
  PLAYERS.forEach((n, i) => rules.push(rowRule(`=$${s}2="${n}"`, all).setBackground(PLAYER_COLORS[i]).build()));
  rules.push(rowRule(`=OR(${BOSSES.map(n => `$${s}2="${n}"`).join(',')})`, all).setBackground(BOSS_COLOR).build());
  rules.push(rowRule(`=AND($${t}2<>"",OR($${s}2="",$${s}2="ナレーション"))`, all).setFontColor(NARRATION_FONT).setItalic(true).build());
  sheet.setConditionalFormatRules(rules);
}

// 上の行と同じで書かなくてよい id・phase を消す。ゲームに入る中身は変わらない
// (tools/dialoguegen の buildFileJSON / buildBossFileJSON と同じ決まりで判断する)
function clearRepeats(sheet, col, rows, isBoss) {
  const read = name => col(name) ? sheet.getRange(2, col(name), rows, 1).getValues().map(r => String(r[0]).trim()) : [];
  const text = read('text'), title = read('title'), battle = read('battle'), wait = read('wait');
  const hasLine = i => !!(text[i] || title[i] || battle[i] || wait[i]);
  const phases = read('phase');
  const phaseWords = isBoss ? { battle: 'battle', '戦闘前': 'battle', clear: 'clear', '撃破後': 'clear' }
                            : { first: 'first', '1回目': 'first', repeat: 'repeat', '2回目以降': 'repeat' };
  const ids = isBoss ? [] : read('id');
  // id・phase 以外に何か書いてあるか(曲だけの行などは、id を消すと取り込まれなくなるので残す)
  const lastCol = sheet.getLastColumn();
  const skip = [col('id'), col('phase')];
  const others = sheet.getRange(2, 1, rows, lastCol).getValues()
    .map(r => r.some((v, j) => skip.indexOf(j + 1) < 0 && String(v).trim() !== ''));
  let idChanged = false, phaseChanged = false;
  let prevID = '', prevPhase = '', drafting = false;

  for (let i = 0; i < rows; i++) {
    const phaseCell = (phases[i] || '').toLowerCase();
    if (isBoss) {
      if (phaseCell === DRAFT) { drafting = true; prevPhase = ''; continue; }
      if (!phaseCell && drafting) continue;
      drafting = false;
      if (!phaseCell && !text[i] && !title[i] && !wait[i]) continue;
      const phase = phaseCell ? phaseWords[phaseCell] : prevPhase;
      if (phaseCell && phase && phase === prevPhase && (text[i] || title[i] || wait[i] || !others[i])) { phases[i] = ''; phaseChanged = true; }
      if (phase) prevPhase = phase;
      continue;
    }
    const id = ids[i];
    if (!id && !hasLine(i)) continue;
    if (id === DRAFT) { drafting = true; prevID = ''; continue; }
    if (!id && drafting) continue;
    drafting = false;
    const effID = id || prevID;
    if (!effID) continue;
    const blankPhase = effID === prevID ? prevPhase : 'first';
    let phase = blankPhase;
    if (phaseCell) {
      phase = phaseWords[phaseCell];
      if (!phase) { prevID = effID; continue; } // 書きまちがいはそのまま残す(取り込みでエラーになる)
      if (phase === blankPhase) { phases[i] = ''; phaseChanged = true; }
    }
    if (id && id === prevID && (hasLine(i) || (!others[i] && phase === blankPhase))) { ids[i] = ''; idChanged = true; }
    prevID = effID;
    prevPhase = phase;
  }
  const write = (name, values) => sheet.getRange(2, col(name), rows, 1).setValues(values.map(v => [v]));
  if (idChanged) write('id', ids);
  if (phaseChanged) write('phase', phases);
}

// 見出しのある一番右の列番号(1始まり)。途中の空き列は飛ばさない
function lastHeaderColumn(header) {
  let last = 0;
  header.forEach((h, i) => { if (h !== '') last = i + 1; });
  return last;
}

// 'talk_sad(悲しい)' のような一覧から、キー → 表示 の対応を作る
function keyedLabels(list) {
  const out = {};
  for (const label of list) out[label.replace(/[(（].*$/, '')] = label;
  return out;
}

function replaceCodes(range, codes) {
  const values = range.getValues();
  let changed = false;
  for (const row of values) {
    const v = String(row[0]).trim();
    if (Object.prototype.hasOwnProperty.call(codes, v.toLowerCase()) && codes[v.toLowerCase()] !== v) {
      row[0] = codes[v.toLowerCase()];
      changed = true;
    }
  }
  if (changed) range.setValues(values);
}

function setList(range, list, strict) {
  const rule = SpreadsheetApp.newDataValidation()
    .requireValueInList(list, true)
    .setAllowInvalid(!strict)
    .build();
  range.setDataValidation(rule);
}

function rowRule(formula, range) {
  return SpreadsheetApp.newConditionalFormatRule().whenFormulaSatisfied(formula).setRanges([range]);
}

function columnLetter(n) {
  let s = '';
  for (; n > 0; n = Math.floor((n - 1) / 26)) s = String.fromCharCode(65 + (n - 1) % 26) + s;
  return s;
}
