const state = {
  agents: {},
  frames: {},
  selected: new Set(),
  remoteAgentId: null,
  remoteMode: 'view',
  demoActive: false,
  activeKey: '',
  roomId: '',
  installRole: 'master',
  locationFilter: 'ALL',
  permQueue: [],
  ws: null,
};

function toast(msg) {
  const el = document.getElementById('toast');
  el.textContent = msg;
  el.style.display = 'block';
  setTimeout(() => { el.style.display = 'none'; }, 3400);
}

function openAbout() {
  document.getElementById('aboutModal').classList.add('open');
}

async function refreshStatus() {
  const res = await fetch('/api/status');
  const data = await res.json();
  state.activeKey = data.active_key || '';
  state.roomId = data.room_id || '';
  state.installRole = data.install_role || 'master';

  const rb = document.getElementById('relayBadge');
  rb.textContent = data.relay_connected ? 'Relay: Connected' : 'Relay: Offline';
  rb.className = 'badge ' + (data.relay_connected ? 'ok' : 'warn');
  document.getElementById('keyBadge').textContent = data.active_key ? `Key: ${data.active_key}` : 'Key: None';

  const bothBtn = document.getElementById('bothModeBtn');
  if (bothBtn) {
    bothBtn.classList.toggle('hidden', state.installRole !== 'both');
  }
  if (data.tailscale_ip) {
    const tb = document.getElementById('tsBadge');
    tb.textContent = `Tailscale: ${data.tailscale_ip}`;
    tb.classList.remove('hidden');
  }
}

async function openBothPrivacyModal() {
  document.getElementById('bothPrivacyModal').classList.add('open');
  const res = await fetch('/api/both-privacy');
  const d = await res.json();
  const box = document.getElementById('bothModalStatus');
  if (!d.agent_online) {
    box.textContent = d.error || 'Local Student Agent is not running on this PC.';
    return;
  }
  box.innerHTML = `<b>Endpoint:</b> ${d.hostname} | <b>Parent Key:</b> ${d.key_name || 'None'} | <b>Connected Parent Masters:</b> ${(d.active_masters || []).length}`;
  document.getElementById('bmContinuous').checked = (d.continuous_monitor !== false);
  document.getElementById('bmPaused').checked = !!d.monitoring_paused;
  document.getElementById('bmRemote').checked = (d.allow_remote_control !== false);
}

async function saveBothModalPrivacy() {
  const res = await fetch('/api/both-privacy', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      continuous_monitor: document.getElementById('bmContinuous').checked,
      monitoring_paused: document.getElementById('bmPaused').checked,
      allow_remote_control: document.getElementById('bmRemote').checked,
    }),
  });
  const d = await res.json();
  toast(d.ok ? 'Updated Parent Master privacy preferences' : ('Error: ' + d.error));
  if (d.ok) document.getElementById('bothPrivacyModal').classList.remove('open');
}

function connectWS() {
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const ws = new WebSocket(`${proto}//${location.host}/ws/ui`);
  state.ws = ws;
  ws.onmessage = (ev) => {
    const env = JSON.parse(ev.data);
    if (env.type === 'agent_update') {
      const a = env.payload;
      state.agents[a.id] = a;
      if (a.monitoring_paused) delete state.frames[a.id];
      renderGrid();
    } else if (env.type === 'frame') {
      const f = env.payload;
      const ag = state.agents[f.agent_id];
      if (ag && ag.monitoring_paused) return;
      state.frames[f.agent_id] = `data:image/jpeg;base64,${f.data_b64}`;
      const img = document.getElementById(`img-${f.agent_id}`);
      const wait = document.getElementById(`wait-${f.agent_id}`);
      if (img) {
        img.src = state.frames[f.agent_id];
        img.classList.remove('hidden');
        if (wait) wait.classList.add('hidden');
      }
      if (state.remoteAgentId === f.agent_id) {
        document.getElementById('remoteImg').src = state.frames[f.agent_id];
      }
    } else if (env.type === 'screenshot') {
      const f = env.payload;
      const a = document.createElement('a');
      a.href = `data:image/jpeg;base64,${f.data_b64}`;
      a.download = `amuran-screenshot-${f.agent_id}-${Date.now()}.jpg`;
      a.click();
      toast(`Screenshot saved for ${f.agent_id}`);
    } else if (env.type === 'collected_file') {
      const cf = env.payload;
      const a = document.createElement('a');
      a.href = `data:application/octet-stream;base64,${cf.data_b64}`;
      a.download = cf.filename || `collected-${cf.agent_id}`;
      a.click();
      toast(`Collected file "${cf.filename}" (${cf.size} bytes)`);
    } else if (env.type === 'auth_result') {
      if (!env.payload.ok) {
        toast(`Auth rejected on ${env.payload.agent_id}: ${env.payload.message}`);
      } else {
        toast(`E2EE active on ${env.payload.agent_id} (${env.payload.role})`);
      }
    } else if (env.type === 'relay_status') {
      refreshStatus();
    } else if (env.type === 'permission_request') {
      enqueuePermissionRequest(env.payload);
    } else if (env.type === 'permission_resolved') {
      removePermissionRequest(env.payload.request_id);
    }
  };
  ws.onclose = () => setTimeout(connectWS, 2000);
}

function renderPermissionModal() {
  const modal = document.getElementById('permModal');
  if (!state.permQueue.length) {
    modal.classList.remove('open');
    return;
  }
  const pr = state.permQueue[0];
  document.getElementById('permHost').textContent = `${pr.hostname || pr.agent_id} (${pr.agent_id})`;
  document.getElementById('permUser').textContent = pr.username || '-';
  document.getElementById('permAction').textContent = (pr.action || 'uninstall').toUpperCase();
  document.getElementById('permReason').textContent = pr.reason || 'Student requested protected action';
  document.getElementById('permReqId').textContent = pr.request_id;
  document.getElementById('permCountBadge').textContent = `${state.permQueue.length} Pending`;
  modal.classList.add('open');
}

function enqueuePermissionRequest(pr) {
  if (!pr || !pr.request_id) return;
  if (!state.permQueue.some(x => x.request_id === pr.request_id)) {
    state.permQueue.push(pr);
  }
  renderPermissionModal();
  toast(`Permission requested by ${pr.hostname || pr.agent_id}: ${pr.action}`);
}

function removePermissionRequest(reqId) {
  state.permQueue = state.permQueue.filter(x => x.request_id !== reqId);
  renderPermissionModal();
}

async function loadPendingPermissions() {
  try {
    const res = await fetch('/api/permissions');
    const data = await res.json();
    for (const pr of (data.requests || [])) enqueuePermissionRequest(pr);
  } catch (_) {}
}

async function respondPermission(approved) {
  if (!state.permQueue.length) return;
  const pr = state.permQueue[0];
  const res = await fetch('/api/permission', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      agent_id: pr.agent_id,
      request_id: pr.request_id,
      approved,
      reason: approved ? 'Approved by Master Console' : 'Denied by Master Console',
    }),
  });
  const data = await res.json();
  if (data.error) toast(data.error);
  else toast(approved ? `Approved ${pr.action} for ${pr.hostname || pr.agent_id}` : `Denied ${pr.action}`);
  removePermissionRequest(pr.request_id);
}

function renderGrid() {
  const allList = Object.values(state.agents);
  const q = (document.getElementById('searchInput').value || '').toLowerCase().trim();

  const locs = new Set(['ALL']);
  for (const a of allList) locs.add(a.location || 'Classroom');
  const pillBox = document.getElementById('locationPills');
  pillBox.innerHTML = '';
  for (const l of locs) {
    const p = document.createElement('button');
    p.className = 'pill' + (state.locationFilter === l ? ' active' : '');
    p.textContent = l === 'ALL' ? `All (${allList.length})` : l;
    p.onclick = () => { state.locationFilter = l; renderGrid(); };
    pillBox.appendChild(p);
  }

  const list = allList.filter(a => {
    if (state.locationFilter !== 'ALL' && (a.location || 'Classroom') !== state.locationFilter) return false;
    if (q) {
      const hay = `${a.hostname} ${a.username} ${a.local_ip} ${a.tailscale_ip || ''} ${a.location} ${a.id}`.toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  });

  document.getElementById('emptyMonitor').classList.toggle('hidden', allList.length > 0);
  const grid = document.getElementById('computerGrid');

  const visibleIds = new Set(list.map(a => a.id));
  Array.from(grid.children).forEach(ch => {
    if (!visibleIds.has(ch.dataset.id)) ch.remove();
  });

  for (const a of list) {
    let card = grid.querySelector(`.card[data-id="${CSS.escape(a.id)}"]`);
    const mastersCount = (a.active_masters || []).length;
    const masterTag = mastersCount > 1 ? ` · ${mastersCount} Masters` : '';
    const viewOnlyTag = (a.allow_remote_control === false || a.read_only) ? ' · View-Only' : '';
    const src = a.monitoring_paused ? '' : (state.frames[a.id] || '');
    const waitMsg = a.monitoring_paused ? 'Privacy Paused (Both Mode)' : 'Awaiting encrypted stream...';
    const netTag = (a.network_mode === 'lan_only') ? 'LAN ONLY' : 'ANY NET';
    const roleTag = (a.install_role === 'both') ? ' · BOTH' : '';

    if (!card) {
      card = document.createElement('div');
      card.dataset.id = a.id;
      card.className = 'card' + (state.selected.has(a.id) ? ' selected' : '');
      card.onclick = () => {
        if (state.selected.has(a.id)) state.selected.delete(a.id);
        else state.selected.add(a.id);
        card.classList.toggle('selected', state.selected.has(a.id));
      };
      card.ondblclick = (ev) => {
        ev.stopPropagation();
        state.selected.clear();
        state.selected.add(a.id);
        card.classList.add('selected');
        openRemote(a.allow_remote_control === false ? 'view' : 'control');
      };
      card.innerHTML = `
        <div class="card-screen">
          <img id="img-${a.id}" class="${src ? '' : 'hidden'}" src="${src}" />
          <span id="wait-${a.id}" class="${src ? 'hidden' : ''}" style="color:${a.monitoring_paused ? '#FBBF24' : '#4B6356'};font-size:12px;">${waitMsg}</span>
          <span class="loc-pill" id="loc-${a.id}">${a.location || 'Classroom'}${roleTag}</span>
          <span class="e2ee-pill" id="e2ee-${a.id}">AES-256-GCM${masterTag}${viewOnlyTag}</span>
        </div>
        <div class="card-meta">
          <div>
            <div class="card-title"><span id="dot-${a.id}" class="status-dot ${a.online ? 'on' : 'off'}"></span><span id="host-${a.id}">${a.hostname || a.id}</span></div>
            <div class="card-sub" id="sub-${a.id}">${a.username || 'user'} · ${a.local_ip}${a.tailscale_ip ? ' · TS:' + a.tailscale_ip : ''}</div>
          </div>
          <div style="display:flex;gap:4px;align-items:center;">
            <span class="badge" id="mode-${a.id}">${(a.connection_mode || 'lan').toUpperCase()} · ${netTag}</span>
            <button class="btn primary" style="padding:3px 8px;font-size:11px;" onclick="event.stopPropagation(); quickControl('${a.id}')">${a.allow_remote_control === false ? 'View' : 'Control'}</button>
          </div>
        </div>
      `;
      grid.appendChild(card);
    } else {
      card.classList.toggle('selected', state.selected.has(a.id));
      const dot = document.getElementById(`dot-${a.id}`);
      if (dot) dot.className = 'status-dot ' + (a.online ? 'on' : 'off');
      const e2 = document.getElementById(`e2ee-${a.id}`);
      if (e2) e2.textContent = `AES-256-GCM${masterTag}${viewOnlyTag}`;
      const loc = document.getElementById(`loc-${a.id}`);
      if (loc) loc.textContent = `${a.location || 'Classroom'}${roleTag}`;
      const sub = document.getElementById(`sub-${a.id}`);
      if (sub) sub.textContent = `${a.username || 'user'} · ${a.local_ip}${a.tailscale_ip ? ' · TS:' + a.tailscale_ip : ''}`;
      const mb = document.getElementById(`mode-${a.id}`);
      if (mb) mb.textContent = `${(a.connection_mode || 'lan').toUpperCase()} · ${netTag}`;
      const img = document.getElementById(`img-${a.id}`);
      const wait = document.getElementById(`wait-${a.id}`);
      if (img && wait) {
        if (src) {
          img.src = src;
          img.classList.remove('hidden');
          wait.classList.add('hidden');
        } else {
          img.classList.add('hidden');
          wait.textContent = waitMsg;
          wait.style.color = a.monitoring_paused ? '#FBBF24' : '#4B6356';
          wait.classList.remove('hidden');
        }
      }
    }
  }
}

function quickControl(id) {
  state.selected.clear();
  state.selected.add(id);
  renderGrid();
  const a = state.agents[id];
  openRemote((a && a.allow_remote_control === false) ? 'view' : 'control');
}

function selectAll() {
  Object.keys(state.agents).forEach(id => state.selected.add(id));
  renderGrid();
}
function clearSelection() {
  state.selected.clear();
  renderGrid();
}

async function sendFeature(uid, action, args = {}) {
  const ids = Array.from(state.selected);
  if (ids.length === 0) {
    toast('Select at least one computer first');
    return;
  }
  await fetch('/api/feature', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ agent_ids: ids, feature_uid: uid, action, arguments: args }),
  });
  toast(`Command sent (${action}) to ${ids.length} PC(s)`);
}

function promptTextMessage() {
  const msg = prompt('Enter message to display on selected student PC(s):');
  if (msg) sendFeature('e75ae9c8-ac17-4d00-8f0d-019348346208', 'start', { message: msg });
}
function promptStartApp() {
  const cmd = prompt('Enter application or command (e.g. notepad.exe):');
  if (cmd) sendFeature('da9ca56a-b2ad-4fff-8f8a-929b2927b442', 'start', { command: cmd });
}
function promptOpenWebsite() {
  const url = prompt('Enter URL (https://...):');
  if (url) sendFeature('8a11a75d-b3db-48b6-b9cb-f8422ddd5b0c', 'start', { url });
}
function promptCollectFile() {
  const filename = prompt('Filename inside Desktop\\AMURAN_Files (leave blank for first file):', '');
  if (filename !== null) sendFeature('5a14c971-e93c-457f-97a0-0b8f1058a58e', 'start', { filename });
}
function switchNetworkMode(mode) {
  sendFeature('c8e12a90-4a11-4f5c-b9e2-119988776602', 'start', { mode });
}
function stopStudentAgent() {
  if (state.selected.size === 0) {
    toast('Select at least one computer first');
    return;
  }
  if (!confirm(`Stop background Student Agent and remove Windows Startup on ${state.selected.size} selected PC(s)?`)) {
    return;
  }
  sendFeature('c8e12a90-4a11-4f5c-b9e2-119988776601', 'start', {});
}
function toggleDemo() {
  if (state.selected.size === 0 && !state.demoActive) {
    toast('Select student PCs to broadcast your screen to');
    return;
  }
  state.demoActive = !state.demoActive;
  const ids = state.selected.size > 0 ? Array.from(state.selected) : Object.keys(state.agents);
  fetch('/api/feature', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ agent_ids: ids, feature_uid: '6f4cd922-b63e-40bf-9451-536065c7cdf9', action: state.demoActive ? 'start' : 'stop' }),
  });
  document.getElementById('demoBtn').textContent = state.demoActive ? 'Stop Demo' : 'Start Demo';
  toast(state.demoActive ? 'Broadcasting live screen Demo...' : 'Stopped Demo');
}
function triggerDistributeFile() {
  if (state.selected.size === 0) { toast('Select at least one computer first'); return; }
  document.getElementById('fileInput').click();
}
function uploadDistributeFile(ev) {
  const file = ev.target.files[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = () => {
    const b64 = reader.result.split(',')[1];
    sendFeature('4a70bd5a-fab2-4a4b-a92a-a1e81d2b75ed', 'start', { filename: file.name, data_b64: b64 });
  };
  reader.readAsDataURL(file);
}

// Remote View / Control
let lastMouseMoveAt = 0;
function updateRemoteHeader() {
  const a = state.agents[state.remoteAgentId];
  const isCtrl = state.remoteMode === 'control';
  document.getElementById('remoteTitle').textContent = `${isCtrl ? 'Remote Control' : 'Remote View'} — ${a ? a.hostname : state.remoteAgentId}`;
  const b = document.getElementById('remoteModeBadge');
  b.textContent = state.inputPaused ? 'INPUT PAUSED' : (isCtrl ? 'FULL CONTROL' : 'VIEW ONLY');
  b.className = 'badge ' + (isCtrl && !state.inputPaused ? 'ok' : 'warn');
  document.getElementById('toggleRemoteModeBtn').textContent = isCtrl ? 'Switch to View Only' : 'Enable Control';
  document.getElementById('pauseInputBtn').textContent = state.inputPaused ? 'Resume Input' : 'Pause Input';
  document.getElementById('remoteImg').style.cursor = isCtrl && !state.inputPaused ? 'crosshair' : 'default';
}
function openRemote(mode) {
  let ids = Array.from(state.selected);
  if (ids.length === 0) {
    const allIds = Object.keys(state.agents);
    if (allIds.length === 1) {
      state.selected.add(allIds[0]);
      ids = [allIds[0]];
      renderGrid();
    } else {
      toast('Select a computer first');
      return;
    }
  }
  state.remoteAgentId = ids[0];
  state.remoteMode = mode;
  state.inputPaused = false;
  updateRemoteHeader();
  const img = document.getElementById('remoteImg');
  img.src = state.frames[state.remoteAgentId] || '';
  document.getElementById('remoteModal').classList.add('open');
  setTimeout(() => img.focus(), 60);
  sendFeature(mode === 'control' ? 'ca00ad68-1709-4abe-85e2-48dff6ccf8a2' : 'a18e545b-1321-4d4e-ac34-adc421c6e9c8', 'start');
}
function toggleRemoteMode() {
  state.remoteMode = state.remoteMode === 'control' ? 'view' : 'control';
  updateRemoteHeader();
  document.getElementById('remoteImg').focus();
}
function toggleInputPause() {
  state.inputPaused = !state.inputPaused;
  updateRemoteHeader();
}
function sendCombo(vks) {
  if (!state.remoteAgentId || state.remoteMode !== 'control' || state.inputPaused || !state.ws) {
    toast('Enable Control mode first');
    return;
  }
  state.ws.send(JSON.stringify({ type: 'input', to: state.remoteAgentId, payload: { kind: 'key_combo', combo: vks } }));
  document.getElementById('remoteImg').focus();
}
function promptTypeText() {
  if (!state.remoteAgentId || state.remoteMode !== 'control' || state.inputPaused || !state.ws) {
    toast('Enable Control mode first');
    return;
  }
  const txt = prompt('Enter text to type onto the remote PC:');
  if (txt) {
    state.ws.send(JSON.stringify({ type: 'input', to: state.remoteAgentId, payload: { kind: 'text', text: txt } }));
  }
}
function closeRemote() {
  if (state.remoteAgentId) {
    fetch('/api/feature', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ agent_ids: [state.remoteAgentId], feature_uid: 'a18e545b-1321-4d4e-ac34-adc421c6e9c8', action: 'stop' }),
    });
  }
  state.remoteAgentId = null;
  document.getElementById('remoteModal').classList.remove('open');
}

const rImg = document.getElementById('remoteImg');
function sendInput(ev) {
  if (!state.remoteAgentId || state.remoteMode !== 'control' || state.inputPaused || !state.ws) return;
  state.ws.send(JSON.stringify({ type: 'input', to: state.remoteAgentId, payload: ev }));
}
function normCoords(e) {
  const r = rImg.getBoundingClientRect();
  return { x: (e.clientX - r.left) / r.width, y: (e.clientY - r.top) / r.height };
}
rImg.addEventListener('mousemove', e => {
  const now = performance.now();
  if (now - lastMouseMoveAt < 40) return;
  lastMouseMoveAt = now;
  const pt = normCoords(e);
  sendInput({ kind: 'mouse_move', x: pt.x, y: pt.y });
});
rImg.addEventListener('mousedown', e => {
  rImg.focus();
  const pt = normCoords(e);
  const btn = e.button === 2 ? 'right' : e.button === 1 ? 'middle' : 'left';
  sendInput({ kind: 'mouse_down', button: btn, x: pt.x, y: pt.y });
});
rImg.addEventListener('mouseup', e => {
  const pt = normCoords(e);
  const btn = e.button === 2 ? 'right' : e.button === 1 ? 'middle' : 'left';
  sendInput({ kind: 'mouse_up', button: btn, x: pt.x, y: pt.y });
});
rImg.addEventListener('wheel', e => {
  e.preventDefault();
  sendInput({ kind: 'mouse_wheel', delta: e.deltaY < 0 ? 120 : -120 });
}, { passive: false });
rImg.addEventListener('contextmenu', e => e.preventDefault());
rImg.addEventListener('keydown', e => {
  e.preventDefault();
  if (e.key && e.key.length === 1 && !e.ctrlKey && !e.altKey && !e.metaKey) {
    sendInput({ kind: 'text', text: e.key });
    return;
  }
  sendInput({ kind: 'key_down', key_code: e.keyCode });
});
rImg.addEventListener('keyup', e => {
  e.preventDefault();
  if (e.key && e.key.length === 1 && !e.ctrlKey && !e.altKey && !e.metaKey) return;
  sendInput({ kind: 'key_up', key_code: e.keyCode });
});

refreshStatus();
loadPendingPermissions();
connectWS();
