const cfgState = {
  roomId: '',
  installRole: 'master',
};

function toast(msg) {
  const el = document.getElementById('toast');
  el.textContent = msg;
  el.style.display = 'block';
  setTimeout(() => { el.style.display = 'none'; }, 3400);
}

function switchSec(name) {
  document.querySelectorAll('.nav-btn').forEach(b => b.classList.toggle('active', b.dataset.sec === name));
  ['general', 'keys', 'onboarding', 'network', 'security', 'both'].forEach(id => {
    document.getElementById('sec-' + id).classList.toggle('hidden', id !== name);
  });
  if (name === 'keys') loadKeys();
  if (name === 'network') { loadDirectory(); refreshTransportStatus(); }
  if (name === 'security') loadAudit();
  if (name === 'both') loadBothPrivacy();
}

document.querySelectorAll('.nav-btn').forEach(btn => {
  btn.addEventListener('click', () => switchSec(btn.dataset.sec));
});

async function refreshStatus() {
  const res = await fetch('/api/status');
  const data = await res.json();
  cfgState.roomId = data.room_id || '';
  cfgState.installRole = data.install_role || 'master';

  const rb = document.getElementById('cfgRelayBadge');
  rb.textContent = data.relay_connected ? 'Relay: Connected' : 'Relay: Offline';
  rb.className = 'badge ' + (data.relay_connected ? 'ok' : 'warn');
  document.getElementById('cfgKeyBadge').textContent = data.active_key ? `Active Key: ${data.active_key}` : 'Active Key: None';
  document.getElementById('cfgRoleBadge').textContent = cfgState.installRole === 'both' ? 'Role: Both (Master + Student)' : 'Role: Master Console';
  document.getElementById('bothNavBtn').classList.toggle('hidden', cfgState.installRole !== 'both');

  if (!document.getElementById('defMasterId').value) document.getElementById('defMasterId').value = data.master_id || '';
  if (data.default_agent_port) document.getElementById('defAgentPort').value = data.default_agent_port;
  if (data.default_location) {
    document.getElementById('defLocation').value = data.default_location;
    if (document.getElementById('docLocation').value === 'Lab-01') document.getElementById('docLocation').value = data.default_location;
  }
  if (data.default_network_mode) {
    document.getElementById('defNetMode').value = data.default_network_mode;
    document.getElementById('docNetworkMode').value = data.default_network_mode;
  }
  if (!document.getElementById('relayUrlInput').value) document.getElementById('relayUrlInput').value = data.relay_url || '';
  if (!document.getElementById('docRelayUrl').value) document.getElementById('docRelayUrl').value = data.relay_url || '';
  if (data.preferred_transport) {
    document.getElementById('docTransport').value = data.preferred_transport;
  }
  if (data.room_id && data.active_fingerprint && data.room_id !== data.active_fingerprint) {
    document.getElementById('roomIdInput').value = data.room_id;
  }
}

async function saveDefaults() {
  const body = {
    master_id: document.getElementById('defMasterId').value.trim(),
    default_agent_port: parseInt(document.getElementById('defAgentPort').value, 10) || 12100,
    default_location: document.getElementById('defLocation').value.trim(),
    default_network_mode: document.getElementById('defNetMode').value || 'auto',
  };
  const res = await fetch('/api/config/defaults', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  const data = await res.json();
  if (data.error) return toast(data.error);
  toast('Saved General & Default configuration');
  refreshStatus();
}

function copyRoomId() {
  if (!cfgState.roomId) return toast('Generate or activate a key first');
  navigator.clipboard.writeText(cfgState.roomId);
  toast('Copied Shared Room ID for Co-Master!');
}

async function loadKeys() {
  const res = await fetch('/api/keys');
  const data = await res.json();
  const tb = document.getElementById('keysTable');
  tb.innerHTML = '';
  for (const k of (data.keys || [])) {
    const tr = document.createElement('tr');
    const isAct = k.type === 'private' && k.name === data.active_key;
    tr.innerHTML = `
      <td><b>${k.name}</b> ${isAct ? '<span class="badge ok">Active</span>' : ''}</td>
      <td>${k.type}</td>
      <td>${k.bits}</td>
      <td style="font-family:monospace;font-size:11px;">${k.fingerprint.slice(0, 28)}...</td>
      <td>
        ${k.type === 'private' ? `<button class="btn" onclick="setActiveKey('${k.name}')">Set Active</button>` : ''}
        <a class="btn" href="/api/keys/export?name=${encodeURIComponent(k.name)}&type=${k.type}">Export PEM</a>
        <button class="btn danger" onclick="deleteKey('${k.name}','${k.type}')">Delete</button>
      </td>
    `;
    tb.appendChild(tr);
  }
}

async function generateKey(askSave = false) {
  const name = document.getElementById('newKeyName').value.trim();
  if (!name) return toast('Enter a key name');
  toast('Generating 4096-bit RSA key pair...');
  const payload = {
    name,
    save_dialog: !!askSave,
    relay_url: document.getElementById('docRelayUrl').value.trim(),
    location: document.getElementById('docLocation').value.trim(),
    network_mode: document.getElementById('docNetworkMode').value || 'auto',
    preferred_transport: document.getElementById('docTransport').value || 'auto',
    format: document.getElementById('docFormat').value || 'amuran',
  };
  const res = await fetch('/api/keys/generate', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) });
  const data = await res.json();
  if (data.error) return toast(data.error);
  if (data.saved_path) {
    toast(`Generated "${name}" and saved directly to ${data.saved_path}`);
  } else {
    toast(`Generated 4096-bit RSA key "${name}"`);
  }
  loadKeys(); refreshStatus();
}

async function importSystemKeys() {
  const res = await fetch('/api/keys/import-system', { method: 'POST', body: '{}' });
  const data = await res.json();
  if (data.error) return toast(data.error);
  toast(`Imported ${(data.imported || []).length} key(s) from C:\\ProgramData\\Veyon\\keys`);
  loadKeys(); refreshStatus();
}

function loadPemFile(ev) {
  const f = ev.target.files[0];
  if (!f) return;
  if (!document.getElementById('importKeyName').value) {
    document.getElementById('importKeyName').value = f.name.replace(/_(private|public)_key\.pem$/i, '').replace(/\.pem$/i, '');
  }
  const r = new FileReader();
  r.onload = () => { document.getElementById('importPemText').value = r.result; };
  r.readAsText(f);
}

function loadCoMasterPem(ev) {
  const f = ev.target.files[0];
  if (!f) return;
  if (!document.getElementById('docCoMasterName').value) {
    document.getElementById('docCoMasterName').value = f.name.replace(/_(private|public)_key\.pem$/i, '').replace(/\.pem$/i, '');
  }
  const r = new FileReader();
  r.onload = () => { document.getElementById('docCoMasterPem').value = r.result; };
  r.readAsText(f);
}

async function importPem() {
  const name = document.getElementById('importKeyName').value.trim();
  const pem_data = document.getElementById('importPemText').value.trim();
  if (!name || !pem_data) return toast('Provide key name and PEM data');
  const res = await fetch('/api/keys/import', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name, pem_data }) });
  const data = await res.json();
  if (data.error) return toast(data.error);
  toast(`Imported ${data.type} key "${data.name}" (${data.bits}-bit)`);
  loadKeys(); refreshStatus();
}

async function setActiveKey(name) {
  await fetch('/api/keys/active', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }) });
  loadKeys(); refreshStatus();
}

async function deleteKey(name, type) {
  await fetch(`/api/keys?name=${encodeURIComponent(name)}&type=${type}`, { method: 'DELETE' });
  loadKeys();
}

function onboardingPayload() {
  return {
    key_name: document.getElementById('docKeyName').value.trim(),
    relay_url: document.getElementById('docRelayUrl').value.trim(),
    location: document.getElementById('docLocation').value.trim(),
    import_password: document.getElementById('docImportPassword').value,
    network_mode: document.getElementById('docNetworkMode').value || 'auto',
    preferred_transport: document.getElementById('docTransport').value || 'auto',
    format: document.getElementById('docFormat').value || 'amuran',
    comaster_name: document.getElementById('docCoMasterName').value.trim(),
    comaster_pem: document.getElementById('docCoMasterPem').value.trim(),
  };
}

async function saveOnboardingAs() {
  const payload = onboardingPayload();
  const res = await fetch('/api/onboarding/save-as', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const d = await res.json();
  if (d.error) return toast(d.error);
  if (d.canceled) return toast('Save As canceled');
  toast(`Saved ${d.path} (${d.format})`);
}

async function createOnboardingDoc() {
  const payload = onboardingPayload();
  const res = await fetch('/api/onboarding/create', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const doc = await res.json();
  if (doc.error) return toast(doc.error);
  const pretty = JSON.stringify(doc, null, 2);
  document.getElementById('docPreview').value = pretty;
  const ext = (doc.format === 'amuran-onboarding-v3') ? 'veyonauth' : 'amuranauth';
  const blob = new Blob([pretty], { type: 'application/json' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = `${doc.key_name}.${ext}`;
  a.click();
  toast(`Created ${doc.key_name}.${ext} (${doc.password_protected ? 'Password Protected, ' : ''}${doc.preferred_transport || 'auto'})`);
}

async function copyRoomCredentials() {
  const res = await fetch('/api/room/credentials');
  const d = await res.json();
  if (!d.room_id) return toast('Generate or activate a key first');
  const txt = JSON.stringify({ room_id: d.room_id, room_secret: d.room_secret, relay_url: d.relay_url }, null, 2);
  await navigator.clipboard.writeText(txt);
  toast('Copied unique Room ID + Room Secret for Co-Master!');
}

async function refreshTransportStatus() {
  try {
    const res = await fetch('/api/transport/status');
    const d = await res.json();
    const tsEl = document.getElementById('tsStatus');
    tsEl.textContent = d.tailscale_ip ? `Tailscale: ${d.tailscale_ip}` : (d.tailscale_installed ? 'Tailscale: Installed (Signed Out)' : 'Tailscale: Not Installed');
    tsEl.className = 'badge ' + (d.tailscale_ip ? 'ok' : '');
    const cfEl = document.getElementById('cfStatus');
    cfEl.textContent = d.cloudflared_url ? `Cloudflare: ${d.cloudflared_url}` : (d.cloudflared_installed ? 'Cloudflare: Installed (Stopped)' : 'Cloudflare: Not Installed');
    cfEl.className = 'badge ' + (d.cloudflared_url ? 'ok' : '');
  } catch (_) {}
}

async function setupTailscale() {
  if (!confirm('Grant permission for AMURAN Monitor to install Tailscale (if not already installed), configure firewall ports, and connect this PC for cross-ISP monitoring?')) {
    return;
  }
  toast('Setting up Tailscale (permission granted)...');
  const res = await fetch('/api/transport/tailscale', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ confirm_permission: true, auto_apply: true }),
  });
  const d = await res.json();
  if (!d.ok) return toast('Tailscale error: ' + (d.error || 'failed'));
  const linkEl = document.getElementById('tsLoginLink');
  if (d.needs_auth && d.login_url) {
    linkEl.innerHTML = `Sign in to Tailscale once, then click Refresh Status: <a href="${d.login_url}" target="_blank" style="color:#34D399;">${d.login_url}</a>`;
  } else {
    linkEl.textContent = `Tailscale Relay active: ${d.relay_url || d.ip}`;
  }
  if (d.relay_url) {
    document.getElementById('relayUrlInput').value = d.relay_url;
    document.getElementById('docRelayUrl').value = d.relay_url;
    document.getElementById('docTransport').value = 'tailscale';
  }
  refreshTransportStatus();
  refreshStatus();
}

async function setupCloudflare() {
  if (!confirm('Grant permission for AMURAN Monitor to install Cloudflare Tunnel CLI (if missing) and open an encrypted HTTPS tunnel for cross-ISP monitoring?')) {
    return;
  }
  toast('Starting Cloudflare Tunnel (permission granted)...');
  const res = await fetch('/api/transport/cloudflare', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ confirm_permission: true, auto_apply: true }),
  });
  const d = await res.json();
  if (!d.ok) return toast('Cloudflare error: ' + (d.error || 'failed'));
  if (d.relay_url) {
    document.getElementById('relayUrlInput').value = d.relay_url;
    document.getElementById('docRelayUrl').value = d.relay_url;
    document.getElementById('docTransport').value = 'cloudflare';
    toast(`Cloudflare Relay ready: ${d.relay_url}`);
  }
  refreshTransportStatus();
  refreshStatus();
}

async function saveRelay() {
  const relay_url = document.getElementById('relayUrlInput').value.trim();
  const room_id = document.getElementById('roomIdInput').value.trim();
  const room_secret = document.getElementById('roomSecretInput').value.trim();
  await fetch('/api/config/relay', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ relay_url, room_id, room_secret }) });
  toast('Updated Relay & Room configuration');
  refreshStatus();
}

async function loadDirectory() {
  const res = await fetch('/api/computers');
  const data = await res.json();
  const tb = document.getElementById('dirTable');
  tb.innerHTML = '';
  for (const c of (data.directory || [])) {
    const tr = document.createElement('tr');
    tr.innerHTML = `
      <td><b>${c.name || c.id}</b></td>
      <td>${c.host}</td>
      <td>${c.port}</td>
      <td>${c.mac || '-'}</td>
      <td><button class="btn danger" onclick="deleteComputer('${c.id}')">Remove</button></td>
    `;
    tb.appendChild(tr);
  }
}

async function addComputer() {
  const name = document.getElementById('compName').value.trim();
  const host = document.getElementById('compHost').value.trim();
  const port = parseInt(document.getElementById('compPort').value, 10) || 12100;
  const mac = document.getElementById('compMac').value.trim();
  if (!host) return toast('Host/IP required');
  await fetch('/api/computers', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name, host, port, mac }) });
  toast(`Connecting to ${host}:${port}...`);
  loadDirectory();
}

async function deleteComputer(id) {
  await fetch(`/api/computers?id=${encodeURIComponent(id)}`, { method: 'DELETE' });
  loadDirectory();
}

async function scanLAN() {
  toast('Scanning LAN (UDP :12101)...');
  const res = await fetch('/api/computers/scan', { method: 'POST' });
  const data = await res.json();
  const n = (data.discovered || []).length;
  toast(n > 0 ? `Discovered ${n} LAN PC(s)!` : 'No LAN Student Agents responded on UDP :12101');
  loadDirectory();
}

async function loadAudit() {
  const res = await fetch('/api/security/audit');
  const data = await res.json();
  const tb = document.getElementById('auditTable');
  tb.innerHTML = '';
  for (const c of (data.controls || [])) {
    const tr = document.createElement('tr');
    tr.innerHTML = `
      <td><b>${c.control}</b></td>
      <td style="color:var(--muted);">${c.detail}</td>
      <td><span class="badge ok">${c.status.toUpperCase()}</span></td>
    `;
    tb.appendChild(tr);
  }
}

async function loadBothPrivacy() {
  const res = await fetch('/api/both-privacy');
  const d = await res.json();
  const box = document.getElementById('bothStatusBox');
  if (!d.agent_online) {
    box.textContent = d.error || 'Local Student Agent is not running yet.';
    return;
  }
  box.innerHTML = `<b>Local Endpoint:</b> ${d.hostname} | <b>Parent Key:</b> ${d.key_name || 'None'} | <b>Active Parent Masters:</b> ${(d.active_masters || []).length}`;
  document.getElementById('bothContinuous').checked = (d.continuous_monitor !== false);
  document.getElementById('bothPaused').checked = !!d.monitoring_paused;
  document.getElementById('bothRemote').checked = (d.allow_remote_control !== false);
}

async function saveBothPrivacy() {
  const res = await fetch('/api/both-privacy', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      continuous_monitor: document.getElementById('bothContinuous').checked,
      monitoring_paused: document.getElementById('bothPaused').checked,
      allow_remote_control: document.getElementById('bothRemote').checked,
    }),
  });
  const d = await res.json();
  toast(d.ok ? 'Updated Parent Master privacy preferences' : ('Error: ' + d.error));
  loadBothPrivacy();
}

async function importParentOnboarding() {
  const f = document.getElementById('bothDocFile').files[0];
  if (!f) return toast('Select an .amuranauth or .veyonauth file first');
  const txt = await f.text();
  const pw = document.getElementById('bothDocPw').value || '';
  const res = await fetch('/api/both-import', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ doc: txt, password: pw }),
  });
  const d = await res.json();
  toast(d.ok ? 'Enrolled under Parent Master!' : ('Error: ' + d.error));
  loadBothPrivacy();
}

refreshStatus();
