// Web版の音を鳴らす所。ゲーム本体(sound_js.go)と、ページの一時停止(index.html)から使う。
//
// 曲も効果音も、ほどいた音をブラウザに渡して、鳴らすのは全部任せる。ブラウザは音を
// 専用のスレッドで鳴らすので、スマホでゲームの処理が追いつかないときや、読み込みで
// 画面が止まっている間も、音は途切れない。ゲーム本体で音を混ぜて少しずつ渡す作り
// (Ebitengineのaudio)にすると、処理が0.02秒つまっただけで「ぷつっ」と切れる。
(() => {
  const Context = window.AudioContext || window.webkitAudioContext;
  if (!Context) {
    return; // 音の出ないブラウザ。ゲームは音なしで動く
  }

  // これより小さい音は、mp3の末尾に付くすき間として扱う(16ビットの音の1目盛り)。
  const SILENCE = 1 / 32767;
  // 曲を鳴らし始めるまでの余裕(秒)。出だしと繰り返しの継ぎ目をぴったり合わせるため。
  const START_DELAY = 0.05;

  // openContext は端末そのままの細かさ(サンプルレート)で音の出口を開く。端末と違う
  // 細かさにすると、鳴らすたびに変換が入り、音が濁る端末もある。細かすぎる端末では
  // メモリを何倍も使うので48000までにし、粗すぎる端末では44100にする。
  function openContext() {
    const c = new Context({ latencyHint: "balanced" });
    if (c.sampleRate >= 44100 && c.sampleRate <= 48000) {
      return c;
    }
    c.close();
    return new Context({ latencyHint: "balanced", sampleRate: c.sampleRate > 48000 ? 48000 : 44100 });
  }

  const ctx = openContext();
  const sounds = new Map(); // ファイルの場所 → { buffer, seconds: 末尾のすき間を除いた長さ }
  const effectGain = ctx.createGain(); // 効果音全体の音量
  effectGain.connect(ctx.destination);

  function newSource(sound, output) {
    const src = ctx.createBufferSource();
    src.buffer = sound.buffer;
    src.loopEnd = sound.seconds;
    src.connect(output);
    return src;
  }

  // decode はmp3をほどいて、鳴らせるように取っておく。使うメモリの大きさを返す。
  async function decode(path, bytes) {
    let buffer = await ctx.decodeAudioData(bytes.buffer);
    let end = 0;
    for (let ch = 0; ch < buffer.numberOfChannels; ch++) {
      const data = buffer.getChannelData(ch);
      let i = data.length;
      while (i > end && Math.abs(data[i - 1]) < SILENCE) {
        i--;
      }
      end = Math.max(end, i);
    }
    end = end || buffer.length;
    // 効果音は末尾のすき間が長いものが多い。メモリを使うだけなので、切り落とす。
    if (end < buffer.length * 0.9) {
      const trimmed = ctx.createBuffer(buffer.numberOfChannels, end, buffer.sampleRate);
      for (let ch = 0; ch < buffer.numberOfChannels; ch++) {
        trimmed.copyToChannel(buffer.getChannelData(ch).subarray(0, end), ch);
      }
      buffer = trimmed;
    }
    sounds.set(path, { buffer, seconds: end / buffer.sampleRate });
    return buffer.length * buffer.numberOfChannels * 4;
  }

  // ---- 効果音 ----

  let waitingEffect = null;

  // playEffect は効果音をtimes回続けて鳴らす。
  function playEffect(path, times) {
    const sound = sounds.get(path);
    if (!sound) {
      return;
    }
    const src = newSource(sound, effectGain);
    src.loop = times > 1;
    src.start();
    if (times > 1) {
      src.stop(ctx.currentTime + sound.seconds * times);
    }
    // 音が止められている間(最初に画面に触る前や、iPhoneの電話中)に頼まれた音は、
    // 戻ったときに全部重なって鳴らないよう、最後の1つだけ残す。
    if (ctx.state !== "running") {
      if (waitingEffect) {
        waitingEffect.stop();
      }
      waitingEffect = src;
    }
  }

  // ---- 曲(同時に流すのは1つだけ) ----

  let music = null;

  function musicSeconds(m) {
    return (m.intro ? m.intro.seconds : 0) + m.main.seconds;
  }

  function musicPosition(m) {
    return m.pausedAt !== null ? m.pausedAt : Math.max(0, ctx.currentTime - m.zero);
  }

  // playFrom は曲をposition秒目から鳴らす。
  function playFrom(m, position) {
    const start = ctx.currentTime + START_DELAY;
    const introLeft = Math.max(0, (m.intro ? m.intro.seconds : 0) - position);
    const main = newSource(m.main, m.gain);
    main.loop = m.loop;
    m.sources = [main];
    if (introLeft > 0) {
      const intro = newSource(m.intro, m.gain);
      intro.start(start, position, introLeft);
      m.sources.push(intro);
      main.start(start + introLeft);
    } else {
      const inMain = position - (musicSeconds(m) - m.main.seconds);
      main.start(start, m.loop ? inMain % m.main.seconds : inMain);
    }
    m.zero = start - position; // 曲の頭が鳴った(ことになる)時刻
    m.pausedAt = null;
  }

  // silence は鳴っている曲を止める。いきなり止めると「ぷつっ」と鳴るので、ごく短く
  // 音を下げてから止める。
  function silence(m) {
    const now = ctx.currentTime;
    m.gain.gain.setTargetAtTime(0, now, 0.005);
    for (const src of m.sources) {
      src.stop(now + 0.04);
    }
    m.sources = [];
  }

  function stopMusic() {
    if (music) {
      silence(music);
      music = null;
    }
  }

  // startMusic は曲を流す。introPathがあれば、それを1回だけ流してから続ける。
  function startMusic(introPath, path, loop, volume) {
    stopMusic();
    const main = sounds.get(path);
    if (!main) {
      return;
    }
    const gain = ctx.createGain();
    gain.gain.value = volume;
    gain.connect(ctx.destination);
    music = { intro: sounds.get(introPath), main, loop, gain, volume, sources: [], zero: 0, pausedAt: null };
    playFrom(music, 0);
  }

  function setMusicVolume(volume) {
    if (!music) {
      return;
    }
    music.volume = volume;
    if (music.pausedAt === null) {
      // 段になって聞こえないよう、なめらかに変える。
      music.gain.gain.setTargetAtTime(volume, ctx.currentTime, 0.015);
    }
  }

  function musicPlaying() {
    return music !== null && music.pausedAt === null && (music.loop || musicPosition(music) < musicSeconds(music));
  }

  function pauseMusic() {
    if (musicPlaying()) {
      const at = musicPosition(music);
      silence(music);
      music.pausedAt = at;
    }
  }

  function resumeMusic() {
    if (music && music.pausedAt !== null) {
      playFrom(music, music.pausedAt);
      music.gain.gain.setTargetAtTime(music.volume, ctx.currentTime + START_DELAY, 0.005);
    }
  }

  // ---- 音を出してよいか ----

  // held はページの側で止めているか(一時停止中の表示。index.html)。
  let held = false;
  // ホーム画面から起動したアプリは、ゲーム本体も画面から離れると止まる(main.go)。
  const installed = navigator.standalone === true ||
    window.matchMedia("(display-mode: standalone), (display-mode: fullscreen)").matches;

  // タブを切り替えたり、スマホでホーム画面に戻ったり画面を消したりして、ページが
  // 見えなくなっている間も止める(ゲームの進行はブラウザが止めるので、そのままだと
  // 曲だけが鳴り続ける)。
  function audible() {
    return !held && !document.hidden && (!installed || document.hasFocus());
  }

  function sync() {
    (audible() ? ctx.resume() : ctx.suspend()).catch(() => {});
  }
  document.addEventListener("visibilitychange", sync);
  if (installed) {
    window.addEventListener("blur", sync);
    window.addEventListener("focus", sync);
  }
  // ブラウザは、画面に触るかキーを押すまで音を出させない。iPhoneでは、電話や別の
  // アプリに音を取られた後も同じことがある。触ったときに止まったままなら動かす。
  for (const type of ["touchend", "mouseup", "keyup"]) {
    document.addEventListener(type, () => {
      if (ctx.state !== "running") {
        sync();
      }
    }, true);
  }

  window.gameAudio = {
    decode,
    forget: (path) => sounds.delete(path),
    playEffect,
    setEffectVolume: (volume) => effectGain.gain.setTargetAtTime(volume, ctx.currentTime, 0.015),
    startMusic,
    stopMusic,
    pauseMusic,
    resumeMusic,
    setMusicVolume,
    musicPlaying,
    musicPosition: () => (music ? musicPosition(music) : 0),
    musicSeconds: () => (music ? musicSeconds(music) : 0),
    hold: (on) => {
      held = on;
      sync();
    },
  };
})();
