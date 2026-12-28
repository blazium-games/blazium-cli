// Trusted synthetic project only. The coordinator owns admission and sequencing.
(() => {
  'use strict';
  const files = ['project.blazium', 'main.tscn', 'addons/fixture/plugin.cfg', 'addons/fixture/fixture.gd'];
  const editor = '/blazium.editor';
  const project = '/home/web_user/shared';
  const history = [];
  const queue = [];
  let engine, starting, ready, pending, failed;
  const status = document.getElementById('status');
  const startButton = document.getElementById('start');

  function note(event, data = {}) {
    history.push(Object.freeze({ event, ...data }));
    if (history.length > 128) history.shift();
    if (!status) return;
    if (event === 'ready' || event === 'revision_applied' || event === 'reply' && data.ok)
      status.textContent = 'SharedScene  /  Revision ' + data.revision + '  /  Marker x = ' + data.x;
    if (event === 'failed') status.textContent = 'Editor stopped. ' + data.error;
  }
  function finish(error) {
    if (failed) return;
    failed = error instanceof Error ? error : new Error(String(error));
    note('failed', { error: failed.message });
    for (const item of [ready, pending, ...queue]) if (item) item.reject(failed);
    ready = pending = null;
    queue.length = 0;
  }
  function request(command, timeout) {
    if (failed) return Promise.reject(failed);
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => finish(new Error(command ? 'command_timeout' : 'startup_timeout')), timeout);
      const item = {
        wire: JSON.stringify(command),
        resolve: value => { clearTimeout(timer); resolve(value); },
        reject: e => { clearTimeout(timer); reject(e); }
      };
      if (command) queue.push(item);
      else ready = item;
    });
  }
  function validState(data) {
    return data.ok === true && data.tool === 'scene_get_current' && data.scene === 'res://main.tscn'
      && data.root_name === 'SharedScene' && data.root_type === 'Node2D'
      && Number.isInteger(data.revision) && Number.isInteger(data.x);
  }

  // JavaScriptBridge polls from the editor thread. No re-entrant WASM calls.
  const host = Object.freeze({
    take() {
      if (failed || ready || pending || !queue.length) return '';
      pending = queue.shift();
      return pending.wire;
    },
    publish(message) {
      if (failed) return;
      try {
        const { event, data } = JSON.parse(message);
        if (event === 'failed' || event === 'plugin_exited') return finish(data.error || event);
        if (event === 'ready' || event === 'reply') {
          const item = event === 'ready' ? ready : pending;
          if (!item || (event === 'ready' || data.ok) && !validState(data)) return finish('invalid_plugin_state');
          if (event === 'ready') ready = null;
          else pending = null;
          note(event, data);
          item.resolve(data);
        } else note(event, data);
      } catch { finish('invalid_plugin_event'); }
    }
  });

  async function launch(canvas) {
    if (!['localhost', '127.0.0.1', '[::1]'].includes(location.hostname)) throw new Error('loopback_required');
    if (!window.crossOriginIsolated || typeof SharedArrayBuffer === 'undefined') throw new Error('isolation_required');
    if (!(canvas instanceof HTMLCanvasElement)) throw new Error('canvas_required');
    const EngineClass = window.BlaziumEngine || window.Engine;
    if (typeof EngineClass !== 'function') throw new Error('engine_missing');
    Object.defineProperty(window, '__SharedSceneFixture', { value: host });
    if (startButton) startButton.disabled = true;
    if (status) status.textContent = 'Loading the local editor…';
    note('loading');
    const data = await Promise.all(files.map(async name => {
      const response = await fetch('/engine-bridge/project/' + name,
        { credentials: 'omit', mode: 'same-origin', redirect: 'error', cache: 'no-store' });
      if (!response.ok) throw new Error('missing_fixture_' + name);
      const bytes = await response.arrayBuffer();
      if (!bytes.byteLength || bytes.byteLength > 32768) throw new Error('invalid_fixture_' + name);
      return bytes;
    }));
    engine = new EngineClass({
      // Preallocate workers before entering the editor. Loading project tools and
      // importing files concurrently can exceed the default eight slots.
      emscriptenPoolSize: 32, godotPoolSize: 3,
      executable: editor, canvas, canvasResizePolicy: 0, persistentPaths: [], focusCanvas: true,
      onExit: code => finish('engine_exit_' + code),
    });
    await engine.init(editor);
    if (failed) return;
    files.forEach((file, i) => engine.copyToFS(project + '/' + file, new Uint8Array(data[i])));
    note('files_loaded', { count: data.length });
    await engine.start({ args: ['--editor', '--path', project, '--single-window', '--analytics=declined',
      '--disable-game-mcp', '--disable-crash-handler', 'res://main.tscn'] });
    note('engine_started');
  }
  function start({ canvas = document.querySelector('canvas') } = {}) {
    if (!starting) {
      starting = request(null, 180000);
      launch(canvas).catch(finish);
    }
    return starting;
  }
  async function inspect() {
    if (!starting) throw new Error('start_required');
    await starting;
    return request({ kind: 'inspect' }, 30000);
  }
  async function apply(op) {
    if (!starting) throw new Error('start_required');
    if (!op || Object.keys(op).sort().join(',') !== 'revision,x'
        || !Number.isInteger(op.revision) || op.revision < 1 || op.revision > 2147483647
        || !Number.isInteger(op.x) || op.x < 0 || op.x > 640)
      return { ok: false, error: 'invalid_operation' };
    const { revision, x } = op;
    await starting;
    return request({ kind: 'apply', revision, x }, 30000);
  }
  window.EditorFixture = Object.freeze({ start, inspect, apply, events: () => history.map(e => ({ ...e })) });
  if (startButton) startButton.addEventListener('click', () => start().catch(() => {}));
})();
