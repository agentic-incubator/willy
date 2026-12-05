/* willy explainer: scroll story, parallax and a few small comforts. No dependencies. */
(() => {
  'use strict';

  const root = document.documentElement;
  root.classList.add('js');
  const $ = (sel, el = document) => el.querySelector(sel);
  const $$ = (sel, el = document) => [...el.querySelectorAll(sel)];
  const clamp = (v, lo = 0, hi = 1) => Math.min(hi, Math.max(lo, v));

  const stage = $('#stage');
  const story = $('.story');
  const steps = $$('.step');
  const titleCard = $('.title-card');
  const stops = $('#stops');
  const small = matchMedia('(max-width: 900px)');

  /* ── motion on or off ─────────────────────────────────────────── */
  const prefersLess = matchMedia('(prefers-reduced-motion: reduce)');
  let motion = !prefersLess.matches;
  try {
    const saved = localStorage.getItem('willy-motion');
    if (saved === 'on' || saved === 'off') motion = saved === 'on';
  } catch { /* private mode: fall back to the system setting */ }

  const toggle = $('#motionToggle');
  function applyMotion() {
    root.classList.toggle('no-motion', !motion);
    toggle.setAttribute('aria-pressed', String(motion));
    $('.mt-label', toggle).textContent = motion ? 'Motion on' : 'Motion off';
    if (!motion) {
      $$('.par, .drift').forEach((el) => { el.style.translate = ''; });
      root.style.removeProperty('--mx');
      root.style.removeProperty('--my');
    }
    requestUpdate();
  }
  toggle.addEventListener('click', () => {
    motion = !motion;
    try { localStorage.setItem('willy-motion', motion ? 'on' : 'off'); } catch { /* ignore */ }
    applyMotion();
  });

  /* ── the Pinglings ────────────────────────────────────────────── */
  // A small seeded generator, so the crowd is the same crowd on every visit.
  function seeded(seed) {
    return () => {
      seed = (seed + 0x6d2b79f5) | 0;
      let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
      t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }
  const rand = seeded(20260609);
  const pick = (list) => list[Math.floor(rand() * list.length)];
  const between = (lo, hi) => lo + rand() * (hi - lo);

  const SKINS = ['#ff4d5e', '#ff3d9a', '#ff8a3d', '#b15cff', '#ff5fa2', '#ff6b4a'];
  const FACES = ['shout', 'shout', 'shout', 'dots', 'dots', 'voice', 'at', 'bang', 'link'];
  const FLAGS = ['Family', 'Year 4 parents', 'Maple Road', 'Book club', 'Five-a-side', 'Lift share', 'Street party', 'Announcements'];

  function makePing({ face, skin, x, y, wave, enter, scale = 1, flag }) {
    const el = document.createElement('span');
    el.className = `ping w${wave} ${enter}`;
    el.style.cssText =
      `left:${x.toFixed(1)}%;bottom:${y.toFixed(1)}%;z-index:${200 - Math.round(y * 2)};` +
      `--skin:${skin};--s:${scale.toFixed(2)};--delay:${Math.round(rand() * 520)}ms;` +
      `--dur:${between(0.45, 0.95).toFixed(2)}s;--d:${(-rand()).toFixed(2)}s`;
    el.innerHTML = `<svg viewBox="0 0 120 150"><use href="#ping-${face}"/></svg>`;
    if (flag) {
      const tag = document.createElement('span');
      tag.className = 'flag';
      tag.textContent = flag;
      el.append(tag);
    }
    return el;
  }

  function fillRow(row, count, yRange, waveAt) {
    const host = $(`.horde[data-row="${row}"]`);
    const flags = row === 'mid' ? [...FLAGS] : [];
    const frag = document.createDocumentFragment();
    for (let i = 0; i < count; i++) {
      // Spread evenly, then nudge, so no two stand exactly on top of each other.
      const x = ((i + 0.5) / count) * 100 + between(-2.2, 2.2);
      const order = rand();
      const wave = order < waveAt[0] ? 1 : order < waveAt[1] ? 2 : order < waveAt[2] ? 3 : 4;
      frag.append(makePing({
        face: pick(FACES), skin: pick(SKINS), x, y: between(...yRange), wave, enter: 'pop',
        scale: between(0.85, 1.25), flag: wave === 2 && flags.length && rand() < 0.75 ? flags.shift() : null,
      }));
    }
    host.append(frag);
  }

  function buildHorde() {
    const few = small.matches;
    $$('.horde').forEach((h) => h.replaceChildren());
    // Rows on the far and middle hills sit inside layers that are 60% of the stage tall.
    fillRow('far', few ? 16 : 30, [58, 74], [0.08, 0.45, 1]);
    fillRow('mid', few ? 12 : 24, [27, 48], [0.05, 0.4, 0.85]);

    const near = $('.horde[data-row="near"]');
    const greeters = few ? [8, 66, 82] : [34, 71, 79];
    const pastel = ['#ffb3c0', '#ffc9a3', '#9befd0'];
    greeters.forEach((x, i) => near.append(makePing({
      face: 'calm', skin: pastel[i], x, y: between(4, 9), wave: 1, enter: x < 50 ? 'from-l' : 'from-r', scale: 0.95,
    })));
    const lanes = few ? [[-3, 12], [60, 103]] : [[-2, 38], [68, 102]];
    const nearCount = few ? 7 : 13;
    for (let i = 0; i < nearCount; i++) {
      const [lo, hi] = lanes[i % 2];
      const x = between(lo, hi);
      const order = rand();
      near.append(makePing({
        face: pick(FACES), skin: pick(SKINS), x, y: between(0, 11), wave: order < 0.25 ? 2 : order < 0.7 ? 3 : 4,
        enter: x < 50 ? 'from-l' : 'from-r', scale: between(0.9, 1.3),
      }));
    }

    const front = $('.horde[data-row="front"]');
    (few ? [-7, 99] : [3, 25, 79, 98]).forEach((x) => front.append(makePing({
      face: pick(['shout', 'bang', 'at', 'dots']), skin: pick(SKINS), x, y: between(-14, -8), wave: 4, enter: 'rise', scale: between(0.9, 1.15),
    })));
  }

  function buildLanes() {
    $$('.lane').forEach((lane, i) => {
      lane.style.setProperty('--i', i);
      const row = $('span', lane);
      const face = row.dataset.face || 'calm';
      row.innerHTML = Array.from({ length: Number(row.dataset.n) },
        () => `<svg viewBox="0 0 120 150"><use href="#ping-${face}"/></svg>`).join('');
    });
  }

  /* ── which step of the story are we on? ───────────────────────── */
  const moonNum = $('#moonNum');
  const moonLabel = $('#moonLabel');
  const MOON = [3, 12, 86, 412, 1284, 1284, 1284, 1284];
  let step = -1;
  let moonShown = 3;
  let moonRaf = 0;

  function moonTo(n) {
    cancelAnimationFrame(moonRaf);
    if (n >= 8) {
      moonNum.textContent = n === 8 ? '1' : '6:00';
      moonLabel.textContent = n === 8 ? 'page' : 'AM';
      moonShown = 1284;
      return;
    }
    moonLabel.textContent = 'unread';
    const from = moonShown;
    const to = MOON[n];
    if (!motion || from === to) {
      moonShown = to;
      moonNum.textContent = to.toLocaleString('en-US');
      return;
    }
    const start = performance.now();
    const tick = (now) => {
      const t = clamp((now - start) / 800);
      moonShown = Math.round(from + (to - from) * (1 - (1 - t) ** 3));
      moonNum.textContent = moonShown.toLocaleString('en-US');
      if (t < 1) moonRaf = requestAnimationFrame(tick);
    };
    moonRaf = requestAnimationFrame(tick);
  }

  function setStep(n) {
    if (n === step) return;
    const before = step;
    step = n;
    stage.dataset.step = String(n);
    for (let k = 1; k <= 9; k++) stage.classList.toggle(`ge${k}`, n >= k);
    moonTo(n);
    // One bright flash as the crowd falls into line; never when jumping around the page.
    if (motion && before === 6 && n === 7) {
      stage.classList.remove('flash-on');
      void stage.offsetWidth;
      stage.classList.add('flash-on');
    }
  }
  stage.addEventListener('animationend', (e) => {
    if (e.animationName === 'flash') stage.classList.remove('flash-on');
  });

  /* ── everything that follows the scroll position ──────────────── */
  const pars = $$('.par').map((el) => ({ el, speed: Number(el.dataset.speed) }));
  const drifts = $$('.drift').map((el) => ({ el, speed: Number(el.dataset.speed) }));
  const stopEls = $$('.stop');
  let queued = false;

  function requestUpdate() {
    if (queued) return;
    queued = true;
    requestAnimationFrame(update);
  }

  function update() {
    queued = false;
    const vh = window.innerHeight;
    const y = window.scrollY;
    const max = root.scrollHeight - vh;
    root.style.setProperty('--page-p', max > 0 ? clamp(y / max).toFixed(4) : '0');

    // The story: how far through, and which card has reached the reading line.
    const box = story.getBoundingClientRect();
    stage.style.setProperty('--p', clamp(-box.top / Math.max(1, box.height - vh)).toFixed(4));
    const line = vh * (small.matches ? 0.82 : 0.52);
    let n = 0;
    for (const s of steps) {
      if (s.getBoundingClientRect().top <= line) n = Number(s.dataset.step);
      else break;
    }
    setStep(n);

    // The route: the lamp travels down the line and lights each stop as it passes.
    const rb = stops.getBoundingClientRect();
    const lamp = vh * 0.62;
    stops.style.setProperty('--route-p', clamp((lamp - rb.top) / rb.height).toFixed(4));
    for (const s of stopEls) {
      const r = s.getBoundingClientRect();
      s.classList.toggle('lit', r.top + r.height * 0.35 < lamp);
    }

    if (!motion) return;
    if (y < vh * 1.2) {
      for (const { el, speed } of pars) el.style.translate = `0 ${(y * speed).toFixed(1)}px`;
    }
    for (const { el, speed } of drifts) {
      const r = el.parentElement.getBoundingClientRect();
      if (r.bottom < -200 || r.top > vh + 200) continue;
      el.style.translate = `0 ${((r.top + r.height / 2 - vh / 2) * speed).toFixed(1)}px`;
    }
  }

  window.addEventListener('scroll', requestUpdate, { passive: true });
  window.addEventListener('resize', requestUpdate);

  // A little depth from the pointer, on devices that have one.
  if (matchMedia('(hover: hover) and (pointer: fine)').matches) {
    let px = 0, py = 0, pq = false;
    window.addEventListener('pointermove', (e) => {
      if (!motion) return;
      px = (e.clientX / window.innerWidth) * 2 - 1;
      py = (e.clientY / window.innerHeight) * 2 - 1;
      if (pq) return;
      pq = true;
      requestAnimationFrame(() => {
        pq = false;
        root.style.setProperty('--mx', px.toFixed(3));
        root.style.setProperty('--my', py.toFixed(3));
      });
    }, { passive: true });
  }

  /* ── the title card changes worlds on the beat ────────────────── */
  let world = 0;
  let titleVisible = true;
  setInterval(() => {
    if (!motion || !titleVisible || document.hidden) return;
    world = (world + 1) % 4;
    titleCard.dataset.world = String(world);
  }, 2600);

  // Scenes that are off screen stop animating.
  const resting = new IntersectionObserver((entries) => {
    for (const entry of entries) {
      entry.target.classList.toggle('is-off', !entry.isIntersecting);
      if (entry.target === titleCard) titleVisible = entry.isIntersecting;
    }
  }, { rootMargin: '120px 0px' });
  [titleCard, stage, $('.route'), $('.foot-scene')].forEach((el) => resting.observe(el));

  /* ── the sample brief: "run it", then each card lights up its part ── */
  const demo = $('#demo');
  const term = $('.term', demo);
  const sampleWindow = $('.bw', demo);
  const view = $('#sampleView');
  const sample = $('#sampleBrief');
  const gets = $$('.get');
  let playing = false;
  let playTimer = 0;

  // Bring one part of the page into the little window.
  function showPart(key) {
    const part = key === 'needs' || key === 'all' ? null : $(`[data-sec="${key}"], [data-sec-inline="${key}"]`, sample);
    const top = part ? view.scrollTop + part.getBoundingClientRect().top - view.getBoundingClientRect().top - 18 : 0;
    view.scrollTo({ top, behavior: motion ? 'smooth' : 'auto' });
  }
  function playDemo() {
    demo.classList.remove('play');
    view.scrollTop = 0;
    void term.offsetWidth; // restart the animations
    demo.classList.add('play');
    playing = true;
    clearTimeout(playTimer);
    playTimer = setTimeout(() => { playing = false; showPart(sample.dataset.hl); }, 4700);
  }
  const firstRun = new IntersectionObserver((entries) => {
    if (!entries.some((e) => e.isIntersecting)) return;
    firstRun.disconnect();
    if (motion) playDemo();
  }, { threshold: 0.6 });
  firstRun.observe(term);
  $('#demoRun').addEventListener('click', playDemo);
  view.addEventListener('scroll', () => {
    sampleWindow.classList.toggle('is-scrolled', view.scrollTop > 24);
  }, { passive: true });

  function highlight(el) {
    gets.forEach((g) => g.classList.toggle('is-on', g === el));
    sample.dataset.hl = el.dataset.hl;
    if (!playing) showPart(el.dataset.hl);
  }
  // The card on the reading line is the one in the light. On a phone the page
  // sticks to the top half of the screen, so the line sits lower.
  const reading = new IntersectionObserver((entries) => {
    const hit = entries.filter((e) => e.isIntersecting).pop();
    if (hit) highlight(hit.target);
  }, { rootMargin: small.matches ? '-76% 0px -20% 0px' : '-45% 0px -45% 0px' });
  gets.forEach((g) => {
    reading.observe(g);
    g.addEventListener('click', () => highlight(g));
  });
  gets[0].classList.add('is-on');

  /* ── copy buttons ─────────────────────────────────────────────── */
  $$('.code').forEach((block) => {
    const button = $('.copy', block);
    button.addEventListener('click', async () => {
      const text = block.dataset.copy;
      try {
        await navigator.clipboard.writeText(text);
      } catch {
        const range = document.createRange();
        range.selectNodeContents($('code', block));
        const sel = getSelection();
        sel.removeAllRanges();
        sel.addRange(range);
        button.textContent = 'Selected';
        return;
      }
      button.textContent = 'Copied';
      button.classList.add('done');
      setTimeout(() => { button.textContent = 'Copy'; button.classList.remove('done'); }, 1600);
    });
  });

  /* ── go ───────────────────────────────────────────────────────── */
  buildHorde();
  buildLanes();
  small.addEventListener('change', () => { buildHorde(); requestUpdate(); });
  applyMotion();
  update();
})();
