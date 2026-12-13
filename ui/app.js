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
  const rbTxt = rb.querySelector('span');
  if (rbTxt) rbTxt.textContent = data.relay_connected ? 'Relay: Connected' : 'Relay: Offline';
  else rb.textContent = data.relay_connected ? 'Relay: Connected' : 'Relay: Offline';
  rb.className = 'badge ' + (data.relay_connected ? 'ok' : 'warn');

  const kb = document.getElementById('keyBadge');
  const kbTxt = kb.querySelector('span');
  const keyLabel = data.active_key ? `Key: ${data.active_key}` : 'Key: None';
  if (kbTxt) kbTxt.textContent = keyLabel;
  else kb.textContent = keyLabel;

  const bothBtn = document.getElementById('bothModeBtn');
  if (bothBtn) {
    bothBtn.classList.toggle('hidden', state.installRole !== 'both');
  }
  if (data.tailscale_ip) {
    const tb = document.getElementById('tsBadge');
    const tbTxt = tb.querySelector('span');
    if (tbTxt) tbTxt.textContent = `Tailscale: ${data.tailscale_ip}`;
    else tb.textContent = `Tailscale: ${data.tailscale_ip}`;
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
  const onlineCnt = allList.filter(a => a.online).length;
  const selSummary = document.getElementById('selectionSummary');
  if (selSummary) {
    selSummary.textContent = `${state.selected.size} selected · ${onlineCnt} online`;
    selSummary.className = 'badge ' + (state.selected.size > 0 ? 'ok' : '');
  }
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
          <span class="card-check" title="Select PC"><svg class="ic" style="width:12px;height:12px;" viewBox="0 0 24 24"><polyline points="20 6 9 17 4 12"/></svg></span>
        </div>
        <div class="card-meta">
          <div>
            <div class="card-title"><span id="dot-${a.id}" class="status-dot ${a.online ? 'on' : 'off'}"></span><span id="host-${a.id}">${a.hostname || a.id}</span></div>
            <div class="card-sub" id="sub-${a.id}">${a.username || 'user'} · ${a.local_ip}${a.tailscale_ip ? ' · TS:' + a.tailscale_ip : ''}</div>
          </div>
          <div style="display:flex;gap:4px;align-items:center;">
            <span class="badge" id="mode-${a.id}">${(a.connection_mode || 'lan').toUpperCase()} · ${netTag}</span>
            <button class="btn primary" style="padding:3px 8px;font-size:11px;" onclick="event.stopPropagation(); quickControl('${a.id}')">
              <svg class="ic" style="width:11px;height:11px;" viewBox="0 0 24 24">${a.allow_remote_control === false ? '<path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/>' : '<path d="M3 3l7.07 16.97 2.51-7.39 7.39-2.51L3 3z"/>'}</svg>
              ${a.allow_remote_control === false ? 'View' : 'Control'}
            </button>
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

let pendingInputResolver = null;
function openActionInput({ title, desc, placeholder = '', defaultVal = '', okLabel = 'Send', allowEmpty = false }) {
  return new Promise(resolve => {
    pendingInputResolver = resolve;
    const modal = document.getElementById('actionInputModal');
    document.getElementById('aimTitle').querySelector('span').textContent = title;
    document.getElementById('aimDesc').textContent = desc;
    const field = document.getElementById('aimField');
    field.placeholder = placeholder;
    field.value = defaultVal;
    field.dataset.allowEmpty = allowEmpty ? '1' : '0';
    document.getElementById('aimOkBtn').textContent = okLabel;
    modal.classList.add('open');
    setTimeout(() => { field.focus(); field.select(); }, 40);
  });
}
function closeActionInput(val) {
  document.getElementById('actionInputModal').classList.remove('open');
  if (pendingInputResolver) {
    const r = pendingInputResolver;
    pendingInputResolver = null;
    r(val);
  }
}
function submitActionInput() {
  const field = document.getElementById('aimField');
  const v = field.value;
  if (!v.trim() && field.dataset.allowEmpty !== '1') {
    toast('Please enter a value first');
    field.focus();
    return;
  }
  closeActionInput(v);
}

let pendingConfirmResolver = null;
function openActionConfirm({ title, desc, okLabel = 'Confirm' }) {
  return new Promise(resolve => {
    pendingConfirmResolver = resolve;
    document.getElementById('acmTitle').querySelector('span').textContent = title;
    document.getElementById('acmDesc').textContent = desc;
    document.getElementById('acmOkBtn').textContent = okLabel;
    document.getElementById('actionConfirmModal').classList.add('open');
  });
}
function closeActionConfirm(ok) {
  document.getElementById('actionConfirmModal').classList.remove('open');
  if (pendingConfirmResolver) {
    const r = pendingConfirmResolver;
    pendingConfirmResolver = null;
    r(!!ok);
  }
}

async function scanLANFromConsole() {
  toast('Scanning LAN (UDP :12101)...');
  try {
    const res = await fetch('/api/computers/scan', { method: 'POST' });
    const d = await res.json();
    const n = (d.discovered || []).length;
    toast(n > 0 ? `Discovered ${n} LAN PC(s)!` : 'No LAN Student Agents responded on UDP :12101');
  } catch (_) {
    toast('LAN scan failed');
  }
}

async function promptTextMessage() {
  if (state.selected.size === 0) return toast('Select at least one computer first');
  const msg = await openActionInput({ title: 'Send Message', desc: 'Enter message to display on selected student PC(s):', placeholder: 'Attention class: please save your work.' });
  if (msg) sendFeature('e75ae9c8-ac17-4d00-8f0d-019348346208', 'start', { message: msg });
}
async function promptStartApp() {
  if (state.selected.size === 0) return toast('Select at least one computer first');
  const cmd = await openActionInput({ title: 'Launch Application', desc: 'Enter executable or command to launch on selected PC(s):', placeholder: 'notepad.exe' });
  if (cmd) sendFeature('da9ca56a-b2ad-4fff-8f8a-929b2927b442', 'start', { command: cmd });
}
async function promptOpenWebsite() {
  if (state.selected.size === 0) return toast('Select at least one computer first');
  const url = await openActionInput({ title: 'Open URL', desc: 'Enter URL to open on selected student PC(s):', placeholder: 'https://example.com' });
  if (url) sendFeature('8a11a75d-b3db-48b6-b9cb-f8422ddd5b0c', 'start', { url });
}
async function promptCollectFile() {
  if (state.selected.size === 0) return toast('Select at least one computer first');
  const filename = await openActionInput({ title: 'Collect Student File', desc: 'Filename inside Desktop\\AMURAN_Files (leave blank to collect first file):', placeholder: 'assignment.pdf', allowEmpty: true });
  if (filename !== null) sendFeature('5a14c971-e93c-457f-97a0-0b8f1058a58e', 'start', { filename });
}
function switchNetworkMode(mode) {
  sendFeature('c8e12a90-4a11-4f5c-b9e2-119988776602', 'start', { mode });
}
async function stopStudentAgent() {
  if (state.selected.size === 0) {
    toast('Select at least one computer first');
    return;
  }
  const ok = await openActionConfirm({
    title: 'Stop Student Agent',
    desc: `Stop background Student Agent and remove Windows Startup on ${state.selected.size} selected PC(s)?`,
    okLabel: 'Stop Agent',
  });
  if (!ok) return;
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
  const ic = document.getElementById('demoBtnIc');
  const txt = document.getElementById('demoBtnTxt');
  if (ic) ic.innerHTML = state.demoActive ? '<rect x="6" y="6" width="12" height="12"/>' : '<polygon points="5 3 19 12 5 21 5 3"/>';
  if (txt) txt.textContent = state.demoActive ? 'Stop Demo' : 'Start Demo';
  document.getElementById('demoBtn').classList.toggle('danger', state.demoActive);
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
  document.getElementById('toggleRemoteTxt').textContent = isCtrl ? 'Switch to View Only' : 'Enable Control';
  document.getElementById('toggleRemoteIc').innerHTML = isCtrl
    ? '<path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/>'
    : '<path d="M3 3l7.07 16.97 2.51-7.39 7.39-2.51L3 3z"/>';
  document.getElementById('pauseInputTxt').textContent = state.inputPaused ? 'Resume Input' : 'Pause Input';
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
async function promptTypeText() {
  if (!state.remoteAgentId || state.remoteMode !== 'control' || state.inputPaused || !state.ws) {
    toast('Enable Control mode first');
    return;
  }
  const txt = await openActionInput({ title: 'Type Text Remotely', desc: 'Enter text to type onto the remote PC:', placeholder: 'Text to send...' });
  if (txt) {
    state.ws.send(JSON.stringify({ type: 'input', to: state.remoteAgentId, payload: { kind: 'text', text: txt } }));
  }
  document.getElementById('remoteImg').focus();
}
function screenshotRemote() {
  if (!state.remoteAgentId) return;
  fetch('/api/feature', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ agent_ids: [state.remoteAgentId], feature_uid: 'd5ee3aac-2a87-4d05-b827-0c20344490bd', action: 'start' }),
  });
  toast('Captured remote snapshot');
}
function toggleRemoteFullscreen() {
  const el = document.getElementById('remoteModalBox');
  if (!document.fullscreenElement) {
    el.requestFullscreen?.();
  } else {
    document.exitFullscreen?.();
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

document.getElementById('aimField')?.addEventListener('keydown', e => {
  if (e.key === 'Enter') { e.preventDefault(); submitActionInput(); }
});
window.addEventListener('keydown', e => {
  if (e.key === 'Escape') {
    if (document.getElementById('actionInputModal').classList.contains('open')) return closeActionInput(null);
    if (document.getElementById('actionConfirmModal').classList.contains('open')) return closeActionConfirm(false);
    if (document.getElementById('aboutModal').classList.contains('open')) return document.getElementById('aboutModal').classList.remove('open');
    if (document.getElementById('bothPrivacyModal').classList.contains('open')) return document.getElementById('bothPrivacyModal').classList.remove('open');
    if (document.getElementById('remoteModal').classList.contains('open') && document.activeElement !== rImg) return closeRemote();
  }
  if (e.ctrlKey && e.key.toLowerCase() === 'a' && !['INPUT', 'TEXTAREA', 'SELECT'].includes(document.activeElement?.tagName) && !state.remoteAgentId) {
    e.preventDefault();
    selectAll();
  }
});

refreshStatus();
loadPendingPermissions();
connectWS();
