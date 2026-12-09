'use strict';

(() => {
  const duration = 10 * 60_000;
  const cues = [1, 2, 4].map(minutes => minutes * 60_000);
  const get = id => document.getElementById(id);
  const board = get('game-clock');
  const digits = get('timer-digits');
  const status = get('timer-status');
  const toggle = get('timer-toggle');
  const audioError = get('timer-audio-error');
  let phase = 'ready';
  let remaining = duration;
  let deadline = 0;
  let ticker;
  let audio;

  function showAudioError(message = '') {
    audioError.textContent = message;
    audioError.hidden = !message;
  }

  async function enableSound(test = false) {
    try {
      const Audio = window.AudioContext || window.webkitAudioContext;
      audio ??= new Audio();
      if (audio.state !== 'running') await audio.resume();
      if (audio.state !== 'running') throw new Error('Audio not running');
      showAudioError();
      if (test) play();
    } catch {
      showAudioError('Sound is unavailable. Check your audio settings and try Test beep.');
    }
  }

  function play(final = false) {
    if (audio?.state !== 'running') {
      showAudioError('Sound didn’t play. Tap Test beep to re-enable audio.');
      return;
    }
    const pattern = final ? [[0, .24, 760], [.32, .24, 760], [.64, .68, 520]]
      : [[0, .22, 920], [.30, .22, 920]];
    for (const [offset, length, frequency] of pattern) {
      const start = audio.currentTime + offset;
      const tone = audio.createOscillator();
      const gain = audio.createGain();
      tone.type = final ? 'sawtooth' : 'square';
      tone.frequency.value = frequency;
      gain.gain.setValueAtTime(0, start);
      gain.gain.linearRampToValueAtTime(final ? .38 : .26, start + .01);
      gain.gain.setValueAtTime(final ? .38 : .26, start + length - .04);
      gain.gain.linearRampToValueAtTime(0, start + length);
      tone.connect(gain);
      gain.connect(audio.destination);
      tone.onended = () => { tone.disconnect(); gain.disconnect(); };
      tone.start(start);
      tone.stop(start + length);
    }
  }

  function render(message) {
    const seconds = Math.ceil(remaining / 1000);
    const display = `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
    if (digits.textContent !== display) digits.textContent = display;
    if (message) {
      board.dataset.state = phase;
      status.textContent = message;
      toggle.textContent = { ready: 'Start', running: 'Pause', paused: 'Resume', finished: 'Start next game' }[phase];
    }
  }

  function tick() {
    if (phase !== 'running') return;
    const now = Math.max(0, deadline - Date.now());
    // If updates were delayed, alert only for the latest threshold crossed.
    const cue = cues.find(mark => remaining > mark && now <= mark);
    remaining = now;
    if (remaining === 0) {
      clearInterval(ticker);
      phase = 'finished';
      render('Time’s up');
      play(true);
    } else if (cue !== undefined) {
      render(`${cue / 60_000} ${cue === 60_000 ? 'minute' : 'minutes'} left`);
      play();
    } else {
      render();
    }
  }

  toggle.addEventListener('click', () => {
    if (phase === 'running') {
      tick();
      if (phase === 'finished') return;
      clearInterval(ticker);
      phase = 'paused';
      render('Game paused');
      return;
    }
    void enableSound();
    if (phase === 'finished') remaining = duration;
    deadline = Date.now() + remaining;
    phase = 'running';
    render('Game in progress');
    ticker = setInterval(tick, 100);
  });
  document.addEventListener('visibilitychange', tick);
  get('timer-reset').addEventListener('click', () => {
    clearInterval(ticker);
    phase = 'ready';
    remaining = duration;
    render('Ready to play');
  });
  get('timer-test').addEventListener('click', () => void enableSound(true));

  const scoreboard = get('scoreboard');
  const scoreToggle = get('score-toggle');
  const undo = get('score-undo');
  const reset = get('score-reset');
  const scores = { one: 0, two: 0 };
  const baskets = [];

  function renderScores() {
    get('score-one').textContent = scores.one;
    get('score-two').textContent = scores.two;
    get('score-status').textContent = `Team 1: ${scores.one}. Team 2: ${scores.two}.`;
    undo.disabled = reset.disabled = baskets.length === 0;
  }

  scoreToggle.addEventListener('click', () => {
    scoreboard.hidden = !scoreboard.hidden;
    scoreToggle.setAttribute('aria-expanded', String(!scoreboard.hidden));
    scoreToggle.textContent = scoreboard.hidden ? 'Show scoreboard' : 'Hide scoreboard';
  });
  scoreboard.querySelectorAll('[data-points]').forEach(button => {
    button.addEventListener('click', () => {
      const { team, points } = button.dataset;
      scores[team] += Number(points);
      baskets.push({ team, points: Number(points) });
      renderScores();
    });
  });
  undo.addEventListener('click', () => {
    const last = baskets.pop();
    if (!last) return;
    scores[last.team] -= last.points;
    renderScores();
  });
  reset.addEventListener('click', () => {
    if (!window.confirm('Reset both scores to zero? The game clock will keep its current time.')) return;
    scores.one = scores.two = baskets.length = 0;
    renderScores();
  });
})();
