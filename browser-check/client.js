// Installed by the test runner in the synthetic editor page after native startup.
(async () => {
  const editor = window.EditorFixture;
  const seen = [];
  let serial = Promise.resolve();
  let session, failure = '', toolsRead = 0;
  function check(condition, message) {
    if (!condition) throw new Error(message);
  }
  async function post(action, fields) {
    const reply = await fetch('/room/' + action, {
      method: 'POST', headers: {'Content-Type': 'application/json'},
      credentials: 'omit', cache: 'no-store', redirect: 'error',
      body: JSON.stringify({...fields, session})
    });
    check(reply.ok, 'local_request_refused');
    return reply.json();
  }
  const registered = editor.events().find(e => e.event === 'schema_verified');
  check(registered?.name === 'blazium_scene_get_current', 'schema_unavailable');
  const admission = await post('join', {schema:registered.name});
  check(admission.ok, 'admission_refused');
  session = admission.session;
  const stream = new EventSource('/events/' + session);
  async function accept(event) {
    if (event.type === 'edit') {
      const {revision, x} = event;
      check(revision === seen.length + 1, 'unexpected_revision');
      const changed = await editor.apply({revision, x});
      const actual = await editor.inspect();
      check(changed.ok && actual.ok && actual.revision === revision && actual.x === x, 'editor_readback_failed');
      const ack = await post('ack', {revision, x});
      check(ack.ok && ack.revision === revision, 'revision_unconfirmed');
      seen.push({revision, x});
    } else if (event.type === 'inspect') {
      const result = await editor.inspect();
      check(result.ok && result.tool === 'scene_get_current', 'native_tool_failed');
      const {scene, root_name, root_type} = result;
      const answer = await post('answer', {serial:event.serial, scene:{scene,root_name,root_type}});
      check(answer.ok, 'scene_return_refused');
      toolsRead++;
    } else throw new Error('unrecognized_notice');
  }
  stream.onmessage = msg => {
    serial = serial.then(() => failure ? undefined : accept(JSON.parse(msg.data))).catch(error => {
      failure = error.message;
      stream.close();
    });
  };
  stream.onerror = () => { failure = 'stream_closed'; stream.close(); };
  window.TestLobby = Object.freeze({
    post,
    status: () => ({seen:seen.slice(),failure,toolsRead,session,connected:stream.readyState===EventSource.OPEN}),
    leave: () => stream.close()
  });
  return {session, head:admission.head};
})()
