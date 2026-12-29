/* ScnuJw Official Website — High-FPS Zero-Idle Interactive Controller. */
(() => {
  'use strict';

  const $ = (s, r = document) => r.querySelector(s);
  const $$ = (s, r = document) => [...r.querySelectorAll(s)];
  const clamp = (v, a, b) => Math.min(b, Math.max(a, v));

  /* ---------------- Theme ---------------- */
  const htmlEl = document.documentElement;
  const metaTheme = $('#meta-theme');
  let saved = null;
  try { saved = localStorage.getItem('scnujw-theme'); } catch {}
  if (saved === 'dark' || saved === 'light') {
    htmlEl.dataset.theme = saved;
    metaTheme.content = saved === 'dark' ? '#0B0D12' : '#F5F6FA';
  }
  $('#theme-toggle').addEventListener('click', () => {
    const next = htmlEl.dataset.theme === 'dark' ? 'light' : 'dark';
    htmlEl.dataset.theme = next;
    try { localStorage.setItem('scnujw-theme', next); } catch {}
    metaTheme.content = next === 'dark' ? '#0B0D12' : '#F5F6FA';
    if (radarVisible) drawRadar(radarT, 0);
  });

  /* ---------------- Dock Elevation & Zero-Blank Scroll Motion ---------------- */
  const dockNav = $('#dock-nav');
  let hasScrolled = false;
  addEventListener('scroll', () => {
    const y = scrollY;
    if (y > 4) hasScrolled = true;
    dockNav.classList.toggle('is-scrolled', y > 24);
  }, { passive: true });

  const revealEls = $$('[data-reveal]');
  if ('IntersectionObserver' in window) {
    const revIo = new IntersectionObserver(
      (entries) => {
        entries.forEach((entry) => {
          if (entry.isIntersecting) {
            if (hasScrolled) entry.target.classList.add('reveal-enter');
            revIo.unobserve(entry.target);
          }
        });
      },
      { rootMargin: '0px 0px -6% 0px', threshold: 0.02 }
    );
    revealEls.forEach((el) => revIo.observe(el));
  }

  /* ---------------- ACT 1: 3D Fanning Card Deck ---------------- */
  const cards = $$('.dcard');
  const deckBtns = $$('.deck-controls button');
  const deckStage = $('#deck-stage');
  let activeCard = 0;
  let tiltX = 0, tiltY = 0, tiltRaf = 0;

  function layoutDeck() {
    const n = cards.length;
    const isMobile = innerWidth <= 680;
    cards.forEach((card, i) => {
      let rel = i - activeCard;
      if (rel > Math.floor(n / 2)) rel -= n;
      if (rel < -Math.floor(n / 2)) rel += n;
      const abs = Math.abs(rel);
      if (isMobile) {
        card.style.transform = `translate3d(${rel * 22}px, 0, 0) scale(${rel === 0 ? 1 : 0.96})`;
        card.style.opacity = rel === 0 ? '1' : '0';
        card.style.pointerEvents = rel === 0 ? 'auto' : 'none';
      } else {
        const tx = rel * (innerWidth < 920 ? 96 : 168);
        const tz = -abs * 108;
        const ry = rel * -15 + (rel === 0 ? tiltY : 0);
        const rx = rel === 0 ? tiltX : 0;
        const sc = 1 - abs * 0.08;
        card.style.transform = `translate3d(${tx}px, ${abs * 9}px, ${tz}px) rotateY(${ry.toFixed(2)}deg) rotateX(${rx.toFixed(2)}deg) scale(${sc.toFixed(3)})`;
        card.style.opacity = String(abs === 0 ? 1 : abs === 1 ? 0.86 : 0.44);
        card.style.pointerEvents = 'auto';
      }
      card.style.zIndex = String(10 - abs);
      card.classList.toggle('is-front', rel === 0);
    });
    deckBtns.forEach((b, i) => b.setAttribute('aria-selected', String(i === activeCard)));
  }

  function focusCard(idx) {
    activeCard = ((idx % cards.length) + cards.length) % cards.length;
    layoutDeck();
  }

  cards.forEach((card, i) => {
    card.addEventListener('click', (e) => {
      if (i !== activeCard) { e.stopPropagation(); focusCard(i); }
    });
  });
  deckBtns.forEach((b) => b.addEventListener('click', () => focusCard(+b.dataset.idx)));

  let dragStartX = null;
  deckStage.addEventListener('pointerdown', (e) => {
    if (!e.target.closest('button')) dragStartX = e.clientX;
  });
  deckStage.addEventListener('pointerup', (e) => {
    if (dragStartX === null) return;
    const dx = e.clientX - dragStartX;
    dragStartX = null;
    if (Math.abs(dx) > 44) focusCard(activeCard + (dx < 0 ? 1 : -1));
  });
  deckStage.addEventListener('pointermove', (e) => {
    if (innerWidth <= 680 || matchMedia('(hover: none)').matches) return;
    const r = deckStage.getBoundingClientRect();
    tiltY = ((e.clientX - r.left) / r.width - 0.5) * 7;
    tiltX = -((e.clientY - r.top) / r.height - 0.5) * 5;
    if (!tiltRaf) {
      tiltRaf = requestAnimationFrame(() => { tiltRaf = 0; layoutDeck(); });
    }
  }, { passive: true });
  deckStage.addEventListener('pointerleave', () => {
    tiltX = 0; tiltY = 0; layoutDeck();
  });
  layoutDeck();

  const ttInfo = $('#hero-tt-info');
  $$('#hero-tt .tt-blk').forEach((b) => {
    b.addEventListener('click', (e) => {
      e.stopPropagation();
      if (activeCard !== 0) { focusCard(0); return; }
      $$('#hero-tt .tt-blk').forEach((x) => x.classList.remove('active'));
      b.classList.add('active');
      ttInfo.textContent = b.dataset.info;
    });
  });

  let gpaVal = 3.86, gpaFrame = 0;
  const heroGpa = $('#hero-gpa'), heroGpaSub = $('#hero-gpa-sub');
  $$('#hero-term-pills button').forEach((btn) => {
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      if (activeCard !== 1) { focusCard(1); return; }
      $$('#hero-term-pills button').forEach((x) => x.classList.remove('on'));
      btn.classList.add('on');
      const from = gpaVal, to = parseFloat(btn.dataset.g), t0 = performance.now(), id = ++gpaFrame;
      heroGpaSub.textContent = `均分 ${btn.dataset.a} · ${btn.dataset.c} 学分`;
      const anim = (now) => {
        if (id !== gpaFrame) return;
        const p = clamp((now - t0) / 420, 0, 1);
        gpaVal = from + (to - from) * (1 - Math.pow(1 - p, 4));
        heroGpa.textContent = gpaVal.toFixed(2);
        if (p < 1) requestAnimationFrame(anim);
      };
      requestAnimationFrame(anim);
    });
  });

  /* ---------------- ACT 2: Daily Timeline ---------------- */
  const orbitBtns = $$('#orbit-tabs button');
  const orbitBeam = $('#orbit-beam');
  const orbitTrack = $('#orbit-track');
  function setOrbit(idx) {
    orbitBtns.forEach((b, i) => b.setAttribute('aria-selected', String(i === idx)));
    orbitBeam.style.setProperty('--stop', String(idx));
    orbitTrack.style.setProperty('--stop', String(idx));
  }
  orbitBtns.forEach((b) => b.addEventListener('click', () => setOrbit(+b.dataset.stop)));

  /* ---------------- ACT 3: Widget Time Preview ---------------- */
  const PHASES = [
    {
      readout: '周三 08:15 · 距首节 15 分钟',
      w41: `<div class="w41-in"><div class="w41-day"><small>周三</small><b>25</b></div><div class="w41-info"><b>概率论 · 一教 302</b><small>08:30 – 10:05</small></div><span class="w-pill soft">15 分钟后</span></div>`,
      w22: `<div class="w22-in"><div class="w22-top"><span>12/25 周三</span><span>第 12 周</span></div><div class="w22-main"><span class="w-pill soft">15 分钟后</span><b>概率论</b><small>08:30 · 一教 302</small></div><div class="w-bar"><i style="width:10%"></i></div></div>`,
      agenda: `<div class="ag-list"><div class="ag-row"><div><b>第三章课后习题</b><small>概率论 · 19 小时后</small></div><span class="w-pill warn">19 小时</span></div><div class="ag-row"><div><b>高等数学期末</b><small>一教 305 · 座位 18</small></div><span class="w-pill soft">14 天后</span></div></div>`,
      w42: `<div class="d42-head"><b>12月25日 · 周三</b><span class="w-pill soft">2 节课</span></div><div class="d42-rows"><div class="d42-r"><span class="t">08:30<br>10:05</span><i class="b" style="--c:#5B8DB8"></i><div><strong>概率论</strong><small>一教 302 · 1–2 节</small></div><span class="w-pill soft">15 分钟后</span></div><div class="d42-r"><span class="t">16:20<br>17:55</span><i class="b" style="--c:#D08A5B"></i><div><strong>心理学导论</strong><small>公教 201 · 7–8 节</small></div></div></div>`,
      w44: `<div class="d42-head"><b>第 12 周</b><span class="w-pill soft">上午</span></div><div class="w44-grid"><div class="w44-col"><div class="w44-dh">一</div><div class="w44-c fill" style="--c:#5B8DB8">高数<br>一教 204</div><div class="w44-c"></div></div><div class="w44-col"><div class="w44-dh">二</div><div class="w44-c"></div><div class="w44-c fill" style="--c:#5FA37A">线代<br>二教 412</div></div><div class="w44-col"><div class="w44-dh on">三</div><div class="w44-c fill" style="--c:#5B8DB8">概率论<br>一教 302</div><div class="w44-c"></div></div><div class="w44-col"><div class="w44-dh">四</div><div class="w44-c fill" style="--c:#4FA6A6">大物<br>实验 403</div><div class="w44-c"></div></div><div class="w44-col"><div class="w44-dh">五</div><div class="w44-c"></div><div class="w44-c fill" style="--c:#C97A8C">体育<br>田径场</div></div></div>`
    },
    {
      readout: '周三 10:45 · 概率论进行中',
      w41: `<div class="w41-in"><div class="w41-day"><small>周三</small><b>25</b></div><div class="w41-info"><b>概率论 · 一教 302</b><small>10:20 – 12:00</small></div><span class="w-pill">进行中</span></div>`,
      w22: `<div class="w22-in"><div class="w22-top"><span>12/25 周三</span><span>第 12 周</span></div><div class="w22-main"><span class="w-pill">进行中</span><b>概率论</b><small>10:20 · 一教 302</small></div><div class="w-bar"><i style="width:62%"></i></div></div>`,
      agenda: `<div class="ag-list"><div class="ag-row"><div><b>第三章课后习题</b><small>概率论 · 16 小时后</small></div><span class="w-pill warn">16 小时</span></div><div class="ag-row"><div><b>高等数学期末</b><small>一教 305 · 座位 18</small></div><span class="w-pill soft">14 天后</span></div></div>`,
      w42: `<div class="d42-head"><b>12月25日 · 周三</b><span class="w-pill">进行中</span></div><div class="d42-rows"><div class="d42-r live"><span class="t">10:20<br>12:00</span><i class="b" style="--c:#5B8DB8"></i><div><strong>概率论</strong><small>一教 302 · 3–4 节</small></div><span class="w-pill">进行中</span></div><div class="d42-r"><span class="t">16:20<br>17:55</span><i class="b" style="--c:#D08A5B"></i><div><strong>心理学导论</strong><small>公教 201 · 7–8 节</small></div><span class="w-pill soft">下一节</span></div></div>`,
      w44: `<div class="d42-head"><b>第 12 周</b><span class="w-pill">进行中</span></div><div class="w44-grid"><div class="w44-col"><div class="w44-dh">一</div><div class="w44-c fill" style="--c:#5B8DB8">高数<br>一教 204</div><div class="w44-c fill" style="--c:#8C7BC4">英语<br>综合 308</div></div><div class="w44-col"><div class="w44-dh">二</div><div class="w44-c fill" style="--c:#5FA37A">线代<br>二教 412</div><div class="w44-c"></div></div><div class="w44-col"><div class="w44-dh on">三</div><div class="w44-c fill" style="--c:#5B8DB8">概率论<br>进行中</div><div class="w44-c fill" style="--c:#D08A5B">心理学<br>公教 201</div></div><div class="w44-col"><div class="w44-dh">四</div><div class="w44-c fill" style="--c:#4FA6A6">大物<br>实验 403</div><div class="w44-c"></div></div><div class="w44-col"><div class="w44-dh">五</div><div class="w44-c fill" style="--c:#C97A8C">体育<br>田径场</div><div class="w44-c"></div></div></div>`
    },
    {
      readout: '周三 21:30 · 今日已上完，切至明日预告',
      w41: `<div class="w41-in"><div class="w41-day"><small>明日</small><b>26</b></div><div class="w41-info"><b>大学物理 · 实验 403</b><small>明天 08:30</small></div><span class="w-pill soft">明日首节</span></div>`,
      w22: `<div class="w22-in"><div class="w22-top"><span>明日预告</span><span>周四</span></div><div class="w22-main"><span class="w-pill soft">明日首节</span><b>大学物理</b><small>08:30 · 实验 403</small></div><div class="w-bar"><i style="width:100%;background:var(--sage)"></i></div></div>`,
      agenda: `<div class="ag-list"><div class="ag-row"><div><b>第三章课后习题</b><small>概率论 · 5 小时后</small></div><span class="w-pill warn">5 小时</span></div><div class="ag-row"><div><b>读书报告初稿</b><small>心理学 · 3 天后</small></div><span class="w-pill soft">3 天后</span></div></div>`,
      w42: `<div class="d42-head"><b>12月26日 · 周四</b><span class="w-pill soft">明日预告</span></div><div class="d42-rows"><div class="d42-r"><span class="t">08:30<br>10:05</span><i class="b" style="--c:#4FA6A6"></i><div><strong>大学物理</strong><small>实验 403 · 1–2 节</small></div><span class="w-pill soft">首节</span></div><div class="d42-r"><span class="t">14:30<br>16:05</span><i class="b" style="--c:#5FA37A"></i><div><strong>物理实验</strong><small>实验 301 · 5–6 节</small></div></div></div>`,
      w44: `<div class="d42-head"><b>第 12 周</b><span class="w-pill soft">明日 2 节</span></div><div class="w44-grid"><div class="w44-col"><div class="w44-dh">一</div><div class="w44-c"></div><div class="w44-c"></div></div><div class="w44-col"><div class="w44-dh">二</div><div class="w44-c"></div><div class="w44-c"></div></div><div class="w44-col"><div class="w44-dh on">三</div><div class="w44-c">已完</div><div class="w44-c"></div></div><div class="w44-col"><div class="w44-dh">四</div><div class="w44-c fill" style="--c:#4FA6A6">明早<br>大物</div><div class="w44-c"></div></div><div class="w44-col"><div class="w44-dh">五</div><div class="w44-c"></div><div class="w44-c"></div></div></div>`
    },
    {
      readout: '周日 20:00 · 自动切至第 13 周',
      w41: `<div class="w41-in"><div class="w41-day"><small>周一</small><b>29</b></div><div class="w41-info"><b>高等数学 · 一教 204</b><small>第 13 周 · 08:30</small></div><span class="w-pill soft">下周预告</span></div>`,
      w22: `<div class="w22-in"><div class="w22-top"><span>下周预告</span><span>第 13 周</span></div><div class="w22-main"><span class="w-pill soft">周一 08:30</span><b>高等数学</b><small>一教 204 · 1–2 节</small></div><div class="w-bar"><i style="width:0%"></i></div></div>`,
      agenda: `<div class="ag-list"><div class="ag-row"><div><b>高等数学期末</b><small>一教 305 · 座位 18</small></div><span class="w-pill warn">10 天后</span></div><div class="ag-row"><div><b>单元写作</b><small>英语 · 周二截止</small></div><span class="w-pill soft">2 天后</span></div></div>`,
      w42: `<div class="d42-head"><b>12月29日 · 周一</b><span class="w-pill soft">第 13 周</span></div><div class="d42-rows"><div class="d42-r"><span class="t">08:30<br>10:05</span><i class="b" style="--c:#5B8DB8"></i><div><strong>高等数学</strong><small>一教 204 · 1–2 节</small></div></div><div class="d42-r"><span class="t">14:30<br>16:05</span><i class="b" style="--c:#8C7BC4"></i><div><strong>大学英语</strong><small>综合 308 · 5–6 节</small></div></div></div>`,
      w44: `<div class="d42-head"><b>第 13 周</b><span class="w-pill">下周预览</span></div><div class="w44-grid"><div class="w44-col"><div class="w44-dh on">一</div><div class="w44-c fill" style="--c:#5B8DB8">高数<br>一教 204</div><div class="w44-c fill" style="--c:#8C7BC4">英语<br>综合 308</div></div><div class="w44-col"><div class="w44-dh">二</div><div class="w44-c fill" style="--c:#5FA37A">线代<br>二教 206</div><div class="w44-c"></div></div><div class="w44-col"><div class="w44-dh">三</div><div class="w44-c fill" style="--c:#5B8DB8">概率论<br>一教 302</div><div class="w44-c"></div></div><div class="w44-col"><div class="w44-dh">四</div><div class="w44-c fill" style="--c:#4FA6A6">大物<br>实验 403</div><div class="w44-c"></div></div><div class="w44-col"><div class="w44-dh">五</div><div class="w44-c"></div><div class="w44-c"></div></div></div>`
    }
  ];

  const widgetSlots = [$('#w-4x1'), $('#w-2x2'), $('#w-agenda'), $('#w-4x2'), $('#w-4x4')];
  function renderPhase(idx, animate = false) {
    const p = PHASES[idx];
    $$('#ts-presets button').forEach((b, i) => b.classList.toggle('on', i === idx));
    $('#ts-readout').textContent = p.readout;
    const htmls = [p.w41, p.w22, p.agenda, p.w42, p.w44];
    widgetSlots.forEach((el, i) => {
      el.innerHTML = htmls[i];
      if (animate) {
        el.classList.remove('swap-in');
        void el.offsetWidth;
        el.classList.add('swap-in');
      }
    });
  }
  $$('#ts-presets button').forEach((b) => b.addEventListener('click', () => renderPhase(+b.dataset.phase, true)));
  renderPhase(1, false);

  /* ---------------- ACT 4A: Viewport-Gated Radar Canvas (0% Idle CPU) ---------------- */
  const radarCv = $('#radar-canvas'), rctx = radarCv.getContext('2d');
  const radarLog = $('#radar-log');
  let rw = 0, rh = 0, radarT = 0, radarLast = 0, radarRaf = 0, radarVisible = false;
  const NODES = [
    { title: '正方教务', ang: -2.4, c: '#5B8DB8' },
    { title: '统一认证', ang: -0.7, c: '#8C7BC4' },
    { title: '砺儒云', ang: 0.75, c: '#D08A5B' },
    { title: '校务行', ang: 2.38, c: '#5FA37A' }
  ];
  let packets = [];

  function sizeRadar() {
    const dpr = Math.min(2, devicePixelRatio || 1);
    rw = radarCv.clientWidth; rh = radarCv.clientHeight;
    if (!rw || !rh) return;
    radarCv.width = Math.round(rw * dpr);
    radarCv.height = Math.round(rh * dpr);
    rctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  }

  function fireBurst() {
    NODES.forEach((_, idx) => {
      packets.push({ node: idx, p: 0, dir: 1, speed: 1.05 + idx * 0.14 });
    });
    radarLog.textContent = '状态：并发请求四路校方服务...';
    setTimeout(() => {
      radarLog.textContent = '状态：同步完成 · 已写入本机缓存';
    }, 1050);
  }
  $('#fire-sync').addEventListener('click', fireBurst);

  function drawRadar(t, dt) {
    if (!rw || !rh) return;
    const dark = htmlEl.dataset.theme === 'dark';
    const cx = rw / 2, cy = rh / 2, rad = Math.min(rw * (rw < 380 ? 0.25 : 0.34), rh * 0.35);
    rctx.clearRect(0, 0, rw, rh);

    [0.48, 0.78, 1.0].forEach((k) => {
      rctx.beginPath();
      rctx.arc(cx, cy, rad * k, 0, Math.PI * 2);
      rctx.strokeStyle = dark ? 'rgba(240,244,252,0.07)' : 'rgba(17,20,28,0.07)';
      rctx.lineWidth = 1;
      rctx.stroke();
    });

    NODES.forEach((n, idx) => {
      const nx = cx + Math.cos(n.ang) * rad * 1.1;
      const ny = cy + Math.sin(n.ang) * rad * 0.94;
      rctx.beginPath();
      rctx.moveTo(cx, cy);
      rctx.lineTo(nx, ny);
      rctx.strokeStyle = dark ? 'rgba(240,244,252,0.12)' : 'rgba(17,20,28,0.12)';
      rctx.setLineDash([4, 4]);
      rctx.stroke();
      rctx.setLineDash([]);

      const ip = (t * 0.32 + idx * 0.25) % 1;
      rctx.beginPath();
      rctx.arc(cx + (nx - cx) * ip, cy + (ny - cy) * ip, 2.5, 0, Math.PI * 2);
      rctx.fillStyle = n.c;
      rctx.globalAlpha = Math.sin(ip * Math.PI) * 0.65;
      rctx.fill();
      rctx.globalAlpha = 1;

      rctx.beginPath();
      rctx.arc(nx, ny, 6, 0, Math.PI * 2);
      rctx.fillStyle = n.c;
      rctx.fill();
      rctx.font = `600 ${rw < 380 ? 11 : 12}px "Inter", "PingFang SC", "Microsoft YaHei UI", sans-serif`;
      rctx.fillStyle = dark ? '#DCE1EC' : '#181C26';
      if (rw < 380) {
        rctx.textAlign = 'center';
        rctx.fillText(n.title, clamp(nx, 38, rw - 38), ny + (ny < cy ? -13 : 20));
      } else {
        rctx.textAlign = nx < cx ? 'right' : 'left';
        rctx.fillText(n.title, nx + (nx < cx ? -13 : 13), ny + 4);
      }
    });

    packets = packets.filter((pk) => {
      pk.p += dt * pk.speed;
      if (pk.p >= 1) {
        if (pk.dir === 1) { pk.dir = -1; pk.p = 0; return true; }
        return false;
      }
      const n = NODES[pk.node];
      const nx = cx + Math.cos(n.ang) * rad * 1.1;
      const ny = cy + Math.sin(n.ang) * rad * 0.94;
      const u = pk.dir === 1 ? pk.p : 1 - pk.p;
      rctx.beginPath();
      rctx.arc(cx + (nx - cx) * u, cy + (ny - cy) * u, 4.8, 0, Math.PI * 2);
      rctx.fillStyle = n.c;
      rctx.fill();
      return true;
    });

    rctx.beginPath();
    rctx.arc(cx, cy, 23, 0, Math.PI * 2);
    rctx.fillStyle = dark ? '#1C2230' : '#0E1015';
    rctx.fill();
    rctx.font = '600 11px "Inter", "PingFang SC", "Microsoft YaHei UI", sans-serif';
    rctx.fillStyle = '#FFFFFF';
    rctx.textAlign = 'center';
    rctx.fillText('本机', cx, cy + 4);
  }

  function radarLoop(ts) {
    if (!radarVisible) { radarRaf = 0; return; }
    const dt = radarLast ? Math.min(0.05, (ts - radarLast) / 1000) : 0.016;
    radarLast = ts;
    radarT += dt;
    drawRadar(radarT, dt);
    radarRaf = requestAnimationFrame(radarLoop);
  }

  sizeRadar();
  drawRadar(0.45, 0);

  if ('IntersectionObserver' in window) {
    new IntersectionObserver((entries) => {
      radarVisible = entries[0].isIntersecting;
      if (radarVisible) {
        sizeRadar();
        radarLast = 0;
        if (!radarRaf) radarRaf = requestAnimationFrame(radarLoop);
      }
    }, { threshold: 0.05 }).observe(radarCv);
  } else {
    radarVisible = true;
    radarRaf = requestAnimationFrame(radarLoop);
  }

  /* ---------------- ACT 4B: Local Storage & Privacy Panel ---------------- */
  const PRIV_DATA = {
    local: [
      { title: '账号与令牌', desc: 'EncryptedSharedPreferences 硬件加密存储。', tag: 'AES-256' },
      { title: '课表与成绩缓存', desc: 'Room 本地持久化，断网可直接翻看。', tag: '离线库' },
      { title: '系统限制', desc: '禁用系统备份与明文流量传输。', tag: '默认关闭' }
    ],
    network: [
      { title: 'jwxt / sso.scnu.edu.cn', desc: '统一认证登录，拉取课表、成绩、考试与评教。', tag: 'HTTPS' },
      { title: 'moodle / certificate.scnu.edu.cn', desc: '查询砺儒云作业课件与校务行证明。', tag: 'HTTPS' },
      { title: '更新检查', desc: '仅核对版本号与摘要，不上传任何学业数据。', tag: '无埋点' }
    ]
  };
  const privPanel = $('#priv-panel');
  function renderPriv(key, animate = false) {
    $$('#priv-seg button').forEach((b) => b.setAttribute('aria-selected', String(b.dataset.p === key)));
    privPanel.innerHTML = PRIV_DATA[key].map((r) => `
      <div class="priv-row">
        <div><b>${r.title}</b><small>${r.desc}</small></div>
        <em>${r.tag}</em>
      </div>
    `).join('');
    if (animate) {
      privPanel.classList.remove('swap-in');
      void privPanel.offsetWidth;
      privPanel.classList.add('swap-in');
    }
  }
  $$('#priv-seg button').forEach((b) => b.addEventListener('click', () => renderPriv(b.dataset.p, true)));
  renderPriv('local', false);

  /* ---------------- Copy, Repo Links & Adaptive Auto-Route Download ---------------- */
  const REPO = ($('meta[name="scnujw-repo"]')?.content || 'https://github.com/azurenigmas/ScnuJw').replace(/\/+$/, '');
  const REPO_SLUG = REPO.replace(/^https?:\/\/github\.com\//i, '');
  $$('[data-gh]').forEach((a) => { a.href = REPO + a.dataset.gh; });

  const dlBtn = $('#btn-download');
  const dlLabel = $('#btn-download-label');
  const dlWinBtn = $('#btn-download-win');
  const dlWinLabel = $('#btn-download-win-label');
  const dlWinZipBtn = $('#btn-download-win-zip');
  const dlWinZipLabel = $('#btn-download-win-zip-label');
  let manifestData = null;
  const resolvedRoutes = {};
  const probePromises = {};

  async function probeEndpoint(probeUrl, targetUrl, timeoutMs = 2600) {
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), timeoutMs);
    const t0 = performance.now();
    try {
      const res = await fetch(probeUrl, { method: 'HEAD', mode: 'cors', cache: 'no-store', signal: ctrl.signal });
      if (!res.ok) throw new Error(String(res.status));
      return { url: targetUrl, ms: performance.now() - t0 };
    } finally {
      clearTimeout(timer);
    }
  }

  function startArtifactProbe(key, cdnUrl, ghUrl, btn) {
    if (!ghUrl && !cdnUrl) return Promise.resolve(REPO + '/releases/latest');
    const seen = new Set();
    const tasks = [];
    const addProbe = (probeUrl, targetUrl) => {
      if (!probeUrl || !targetUrl || seen.has(targetUrl)) return;
      seen.add(targetUrl);
      tasks.push(probeEndpoint(probeUrl, targetUrl));
    };
    if (cdnUrl) {
      addProbe(cdnUrl, cdnUrl);
    }
    if (ghUrl) {
      addProbe(`https://edgeone.gh-proxy.com/${ghUrl}`, `https://edgeone.gh-proxy.com/${ghUrl}`);
      addProbe(`https://gh-proxy.com/${ghUrl}`, `https://gh-proxy.com/${ghUrl}`);
      addProbe(`https://hk.gh-proxy.com/${ghUrl}`, `https://hk.gh-proxy.com/${ghUrl}`);
    }
    if (REPO_SLUG && ghUrl) {
      addProbe(`https://api.github.com/repos/${REPO_SLUG}/releases/latest`, ghUrl);
    }
    const fallbackUrl = cdnUrl || (ghUrl ? `https://edgeone.gh-proxy.com/${ghUrl}` : (REPO + '/releases/latest'));

    const race = tasks.length
      ? Promise.any(tasks).then((win) => win.url).catch(() => fallbackUrl)
      : Promise.resolve(fallbackUrl);

    const p = race.then((url) => {
      resolvedRoutes[key] = url;
      if (btn) btn.href = url;
      return url;
    });
    probePromises[key] = p;
    return p;
  }

  function bindFastDownload(btn, labelEl, key, getUrls) {
    if (!btn) return;
    btn.addEventListener('click', async (e) => {
      const urls = getUrls();
      if (!urls || (!urls.cdn && !urls.gh)) return;
      if (resolvedRoutes[key]) {
        btn.href = resolvedRoutes[key];
        return;
      }
      e.preventDefault();
      const prevText = labelEl ? labelEl.textContent : '';
      if (labelEl) labelEl.textContent = '正在选择较快线路...';
      try {
        const best = await (probePromises[key] || startArtifactProbe(key, urls.cdn, urls.gh, btn));
        if (labelEl) labelEl.textContent = prevText;
        location.href = best;
      } catch {
        if (labelEl) labelEl.textContent = prevText;
        location.href = urls.cdn || urls.gh;
      }
    });
  }

  bindFastDownload(dlBtn, dlLabel, 'android', () =>
    manifestData ? { cdn: manifestData.cdnApkUrl, gh: manifestData.apkUrl } : null
  );
  bindFastDownload(dlWinBtn, dlWinLabel, 'win_setup', () =>
    manifestData?.desktop ? { cdn: manifestData.desktop.cdnInstallerUrl, gh: manifestData.desktop.installerUrl } : null
  );
  bindFastDownload(dlWinZipBtn, dlWinZipLabel, 'win_zip', () =>
    manifestData?.desktop ? { cdn: manifestData.desktop.cdnZipUrl, gh: manifestData.desktop.zipUrl } : null
  );

  fetch('./latest.json', { cache: 'no-cache' })
    .then((r) => (r.ok ? r.json() : null))
    .then((data) => {
      if (!data || !data.version || !data.apkUrl) return;
      manifestData = data;
      const meta = $('#rel-meta');
      if (meta) meta.textContent = `最新版本 v${data.version} · Android 8.0+ / Windows 10+`;

      const apkMb = data.sizeBytes ? `${(data.sizeBytes / 1048576).toFixed(2)} MB` : '';
      const androidMeta = $('#rel-android-meta');
      if (androidMeta) androidMeta.textContent = `v${data.version}${apkMb ? ` · ${apkMb}` : ''} · Android 8.0+`;
      if (dlLabel) dlLabel.textContent = `下载 Android v${data.version}`;
      if (data.sizeBytes > 0) {
        startArtifactProbe('android', data.cdnApkUrl, data.apkUrl, dlBtn);
      }

      if (data.desktop && (data.desktop.installerUrl || data.desktop.cdnInstallerUrl)) {
        const d = data.desktop;
        const ver = d.version || data.version;
        const setupMb = d.installerSizeBytes ? `${(d.installerSizeBytes / 1048576).toFixed(2)} MB` : '';
        const zipMb = d.zipSizeBytes ? `${(d.zipSizeBytes / 1048576).toFixed(2)} MB` : '';
        const winMeta = $('#rel-win-meta');
        if (winMeta) winMeta.textContent = `v${ver}${setupMb ? ` · 安装包 ${setupMb}` : ''} · Windows 10/11 x64`;
        if (dlWinLabel) dlWinLabel.textContent = `下载 Windows 安装包 v${ver}`;
        if (dlWinZipLabel && zipMb) dlWinZipLabel.textContent = `便携版 (.zip · ${zipMb})`;
        startArtifactProbe('win_setup', d.cdnInstallerUrl, d.installerUrl, dlWinBtn);
        if (d.zipUrl || d.cdnZipUrl) {
          startArtifactProbe('win_zip', d.cdnZipUrl, d.zipUrl, dlWinZipBtn);
        }
      }
    })
    .catch(() => {});

  const copyBtn = $('#copy-cmd');
  copyBtn.addEventListener('click', async () => {
    const cmd = 'git clone https://github.com/azurenigmas/ScnuJw.git\ncd ScnuJw\n./gradlew :app:assembleDebug\ncd desktop && go tool mygo build -platform windows/amd64';
    try { await navigator.clipboard.writeText(cmd); } catch {}
    copyBtn.textContent = '已复制';
    setTimeout(() => { copyBtn.textContent = '复制'; }, 1500);
  });

  let resizeTimer = 0;
  addEventListener('resize', () => {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => {
      if (radarVisible) sizeRadar();
      layoutDeck();
    }, 80);
  }, { passive: true });
})();
