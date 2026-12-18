const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');

function dashboard() {
    const elements = new Map();
    const node = () => ({ textContent: '', dataset: {}, style: {}, children: [], classList: { toggle() {} },
        append(...items) { this.children.push(...items); },
        appendChild(item) { this.children.push(item); },
        replaceChildren(...items) { this.children = items; }
    });
    const element = (id) => {
        if (!elements.has(id)) elements.set(id, node());
        return elements.get(id);
    };
    const context = vm.createContext({ console, Date, Set, Map, document: {
        addEventListener() {}, getElementById: element, querySelector: element, createElement: node
    }});
    vm.runInContext(fs.readFileSync(path.join(__dirname, '../web/app.js'), 'utf8'), context);
    vm.runInContext('renderContainerRows = () => {};', context);
    return { run: (code) => vm.runInContext(code, context), element };
}

test('sign-in never defaults to GET and handles submit while the session check is pending', () => {
    const html = fs.readFileSync(path.join(__dirname, '../web/login.html'), 'utf8');
    assert.match(html, /<form[^>]+id="loginForm"[^>]+method="post"/i);
    let ready, submit;
    const context = vm.createContext({
        document: {
            addEventListener(event, handler) { if (event === 'DOMContentLoaded') ready = handler; },
            getElementById() { return { addEventListener(event, handler) { if (event === 'submit') submit = handler; } }; }
        },
        fetch: () => new Promise(() => {})
    });
    vm.runInContext(fs.readFileSync(path.join(__dirname, '../web/login.js'), 'utf8'), context);
    ready();
    assert.equal(typeof submit, 'function');
    let prevented = false;
    submit({preventDefault() { prevented = true; }});
    assert.equal(prevented, true);
});

test('only Update password submits the account form', () => {
    const html = fs.readFileSync(path.join(__dirname, '../web/index.html'), 'utf8');
    const form = html.match(/<form[^>]+id="passwordForm"[\s\S]*?<\/form>/)[0];
    const buttons = form.match(/<button[^>]*>/g);
    assert.equal(buttons.length, 3);
    for (const button of buttons) {
        assert.match(button, button.includes('savePasswordButton') ? /type="submit"/ : /type="button"/);
    }
});

test('old host samples are never labelled Healthy', () => {
    const d = dashboard();
    d.run(`renderRealtime({ts: new Date(Date.now() - 5 * 60_000).toISOString()});`);
    assert.notEqual(d.element('.health-chip').dataset.state, 'healthy');
});

test('unavailable or stale host readings clear text and bars until the next valid sample', () => {
    const d = dashboard();
    d.run(`const sample = {ts:new Date().toISOString(), cpu_cores:4, load_1:2, uptime:3670, processes:52};
        renderRealtime(sample);`);
    assert.equal(d.element('loadBar').style.width, '50%');
    for (const overrides of ["unavailable:['host','load']", "unavailable:['stale']", 'ts:new Date(Date.now()-180000).toISOString()']) {
        d.run(`renderRealtime({...sample,${overrides}});`);
        for (const id of ['uptime', 'processCount', 'loadValue']) assert.equal(d.element(id).textContent, '—');
        assert.equal(d.element('loadBar').style.width, '0%');
    }
    d.run(`renderRealtime({...sample, uptime:0, processes:0, load_1:0});`);
    assert.equal(d.element('uptime').textContent, '0d 0h 0m');
    assert.equal(d.element('processCount').textContent, '0');
    assert.equal(d.element('loadValue').textContent, '0.00 · 0.00 · 0.00');
    d.run('renderRealtime(sample);');
    assert.equal(d.element('uptime').textContent, '0d 1h 1m');
    assert.equal(d.element('processCount').textContent, '52');
    assert.equal(d.element('loadBar').style.width, '50%');
});

test('failed realtime requests do not leave the last reading on the cards', async () => {
    const d = dashboard();
    d.run(`console = {error() {}};
        apiFetch = async () => ({ok:true, json:async () => ({ts:new Date().toISOString(),cpu_percent:85,uptime:1234})})`);
    await d.run('loadRealtime()');
    assert.equal(d.element('cpuBar').style.width, '85%');
    d.run('apiFetch = async () => ({ok:false, status:503})');
    await d.run('loadRealtime()');
    assert.equal(d.element('healthText').textContent, 'Disconnected');
    assert.equal(d.element('cpuBar').style.width, '0%');
    assert.equal(d.element('cpuValue').textContent, '—');
    assert.equal(d.element('uptime').textContent, '—');
});

test('missing rates leave totals visible and a gap in the chart', () => {
    const d = dashboard();
    d.run(`renderRealtime({ts:new Date().toISOString(), unavailable:['network_rate','disk_io'],
        net_rx_total:1024, net_tx_total:512, net_rx_bps:1024, disk_write_bps:1024});`);
    assert.equal(d.element('networkInTotal').textContent, '1 KB');
    assert.equal(d.element('networkOutTotal').textContent, '512 B');
    for (const id of ['networkInRate', 'networkOutRate', 'diskReadValue', 'diskWriteValue']) {
        assert.equal(d.element(id).textContent, '—');
    }
    for (const id of ['networkBar', 'diskIOBar']) assert.equal(d.element(id).style.width, '0%');
    assert.equal(d.run(`chartMetric({net_rx_bps:0,unavailable:['network_rate']},'net_rx_bps','network')`), null);
    d.run(`renderRealtime({ts:new Date().toISOString(), net_rx_bps:0, disk_read_bps:0});`);
    assert.equal(d.element('networkInRate').textContent, '0 B/s');
    assert.equal(d.element('diskReadValue').textContent, '0 B/s');
});

test('disk and network rates keep fractions below one byte per second', () => {
    const d = dashboard();
    for (const [rate, text] of [[0, '0 B/s'], [0.001, '<0.01 B/s'], [0.5, '0.5 B/s'],
        [1, '1 B/s'], [1024, '1 KB/s'], [1048576, '1.00 MB/s']]) {
        assert.equal(d.run(`formatRate(${rate})`), text);
    }
});

test('missing Docker proxy configuration is visible even before the first sample', () => {
    const d = dashboard();
    d.run(`renderContainers({enabled:true, available:false, message:'Set CONTAINER_API_URL', containers:[]});`);
    assert.equal(d.element('containerStatus').textContent, 'Set CONTAINER_API_URL');
    assert.equal(d.element('overviewContainerCard').dataset.state, 'critical');
});

test('an empty Docker inventory is not proof all workloads are healthy', () => {
    const d = dashboard();
    d.run(`renderContainers({enabled:true,available:true,collected_at:new Date().toISOString(),containers:[]});`);
    assert.notEqual(d.element('overviewContainerCard').dataset.state, 'healthy');
});

test('partial Docker stats are not labelled healthy or totalled as zero', () => {
    const d = dashboard();
    d.run(`renderContainers({enabled:true,available:true,partial:true,collected_at:new Date().toISOString(),containers:[{state:'running',stats_available:false}]});`);
    assert.equal(d.element('overviewContainerCard').dataset.state, 'warning');
    assert.equal(d.element('containerMemory').textContent, '—');
});

test('old container stats are not presented as fresh', () => {
    const d = dashboard();
    d.run(`renderContainers({enabled:true,available:true,collected_at:new Date(Date.now()-300_000).toISOString(),containers:[{state:'running',stats_available:true}]});`);
    assert.notEqual(d.element('overviewContainerCard').dataset.state, 'healthy');
    assert.equal(d.element('containerMemory').textContent, '—');
});

test('failed alert and container refreshes clear previously healthy summaries', async () => {
    const d = dashboard();
    d.run(`renderAlerts([]);
        renderContainers({enabled:true, available:true, collected_at:new Date().toISOString(),
            containers:[{state:'running', stats_available:true, memory_used:2048}]});
        scheduleContainerLoad = () => {};
        console = {error() {}};
        apiFetch = async () => ({ok:false, status:503});`);
    assert.equal(d.element('overviewAlertCard').dataset.state, 'healthy');
    assert.equal(d.element('containerMemory').textContent, '2 KB');
    await d.run('Promise.all([loadAlerts(), loadContainers()])');
    assert.equal(d.element('overviewAlertCard').dataset.state, 'warning');
    assert.equal(d.element('overviewAlertValue').textContent, '—');
    assert.equal(d.element('overviewContainerCard').dataset.state, 'critical');
    assert.equal(d.element('containerMemory').textContent, '—');
});

test('unavailable history stays a gap while a real zero remains zero', () => {
    const d = dashboard();
    assert.equal(d.run(`chartMetric({cpu_percent:0,unavailable:['cpu']},'cpu_percent','cpu')`),null);
    assert.equal(d.run(`chartMetric({cpu_percent:0},'cpu_percent','cpu')`),0);
    assert.equal(d.run(`chartMetric({},'cpu_percent','cpu')`),null);
    assert.equal(d.run(`chartMetric({cpu_percent:null},'cpu_percent','cpu')`),null);
});

const disks = [
    { device: '/dev/sda1', mountpoint: '/', fstype: 'ext4', total: 48 * 1024 ** 3, used: 21 * 1024 ** 3, available: 28 * 1024 ** 3, used_percent: 43, stats_available: true },
    { device: '/dev/sdb1', mountpoint: '/mnt/block', fstype: 'ext4', total: 96 * 1024 ** 3, used: 65 * 1024 ** 3, available: 27 * 1024 ** 3, used_percent: 71, stats_available: true }
];

function descendant(node, className) {
    if (node.className === className) return node;
    for (const child of node.children) {
        const found = descendant(child, className);
        if (found) return found;
    }
}

test('system disk and block storage have distinct cards with capacity and available space', () => {
    const d = dashboard();
    d.run(`renderRealtime({ ts: new Date().toISOString(), filesystems: ${JSON.stringify([...disks].reverse())} });`);
    const cards = d.element('filesystemCards').children;
    assert.equal(cards.length, 2);
    assert.equal(descendant(cards[0], 'storage-disk-name').textContent, 'System disk');
    assert.equal(descendant(cards[0], 'storage-mount').textContent, '/');
    assert.equal(descendant(cards[1], 'storage-disk-name').textContent, 'Block storage');
    assert.equal(descendant(cards[1], 'storage-mount').textContent, '/mnt/block');
    assert.equal(descendant(cards[1], 'storage-device').textContent, '/dev/sdb1 · ext4');
    assert.equal(descendant(cards[1], 'storage-used').textContent, '65.00 GB');
    assert.equal(descendant(cards[1], 'storage-total').textContent, 'used of 96.00 GB');
    assert.equal(descendant(cards[1], 'storage-free').textContent, '27.00 GB available');
    assert.equal(descendant(cards[1], 'storage-percent').textContent, '71.0% used');
});

test('unavailable and stale disks never render as empty healthy storage', () => {
    const d = dashboard();
    d.run(`renderFilesystems(${JSON.stringify([disks[0], { ...disks[1], stats_available: false }])}, false, true);`);
    let cards = d.element('filesystemCards').children;
    assert.equal(descendant(cards[0], 'storage-total').textContent, 'used of 48.00 GB');
    assert.equal(descendant(cards[1], 'storage-used').textContent, '—');
    assert.equal(cards[1].dataset.state, 'unavailable');
    d.run(`renderRealtime({ts:new Date(Date.now()-300_000).toISOString(), filesystems:${JSON.stringify(disks)}});`);
    cards = d.element('filesystemCards').children;
    assert.equal(descendant(cards[0], 'storage-disk-status').textContent, 'Stale data');
    assert.equal(descendant(cards[1], 'storage-used').textContent, '—');
});

test('critical block storage affects overall health and unmounted disks disappear', () => {
    const d = dashboard();
    d.run(`renderRealtime({ ts:new Date().toISOString(), filesystems:${JSON.stringify([{ ...disks[1], used_percent: 95 }])} });`);
    assert.equal(d.element('.health-chip').dataset.state, 'critical');
    assert.equal(d.element('filesystemCards').children[0].dataset.state, 'critical');
    d.run(`renderRealtime({ ts:new Date().toISOString(), filesystems:${JSON.stringify([disks[0]])} });`);
    assert.equal(d.element('filesystemCards').children.length, 1);
    assert.equal(descendant(d.element('filesystemCards').children[0], 'storage-mount').textContent, '/');
});

test('boot partitions stay in expandable details and preserve open state across refreshes', () => {
    const d = dashboard();
    const filesystems = [...disks, {...disks[0], mountpoint:'/boot'}, {...disks[0], mountpoint:'/boot/efi'}];
    d.run(`renderFilesystems(${JSON.stringify(filesystems)}, false, false);`);
    assert.equal(d.element('filesystemCards').children.length, 2);
    assert.equal(d.element('filesystemTable').children.length, 2);
    assert.equal(d.element('filesystemSystem').hidden, false);
    assert.equal(d.element('filesystemSystemCount').textContent, '(2)');
    d.element('filesystemSystem').open = true;
    d.run(`renderFilesystems(${JSON.stringify(filesystems)}, false, false);`);
    assert.equal(d.element('filesystemSystem').open, true);
    d.run(`renderFilesystems(${JSON.stringify(disks)}, false, false);`);
    assert.equal(d.element('filesystemSystem').hidden, true);
    assert.equal(d.element('filesystemTable').children.length, 0);
});

test('Telegram status shows safe delivery details and only enables admin test control', async () => {
    const d = dashboard();
    d.run(`state.user={role:'viewer'}; apiFetch=async()=>({ok:true,json:async()=>({enabled:true,pending:2,last_success:'0001-01-01T00:00:00Z',last_failure:'2026-09-21T00:00:00Z',last_error:'Telegram hız sınırı (429)',storage_error:'',dropped:3,ssh:'Kapalı'})});`);
    await d.run('loadTelegram()');
    assert.equal(d.element('telegramState').textContent, 'Telegram etkin');
    assert.match(d.element('telegramDelivery').textContent, /Bekleyen: 2/);
    assert.match(d.element('telegramHealth').textContent, /429/);
    assert.equal(d.element('telegramTest').hidden, true);
    d.run(`state.user={role:'admin'};`);
    await d.run('loadTelegram()');
    assert.equal(d.element('telegramTest').hidden, false);
});

test('Telegram CPU reference exposes fallback and frozen history without inventing a zero baseline', async () => {
    const d = dashboard();
    d.run(`apiFetch=async()=>({ok:true,json:async()=>({enabled:true,pending:0,ssh:'Kapalı',cpu:{history_ready:false,typical_percent:0,warning_threshold:35,critical_threshold:80,measurement_available:false,message:'Sabit eşik'}})});`);
    await d.run('loadTelegram()');
    assert.match(d.element('telegramCPU').textContent, /yetersiz \/ alınamıyor/);
    assert.match(d.element('telegramCPU').textContent, /Güncel CPU ölçümü yok/);
    assert.doesNotMatch(d.element('telegramCPU').textContent, /normal seviyesi: %0/);
    d.run(`apiFetch=async()=>({ok:true,json:async()=>({enabled:true,pending:0,ssh:'Kapalı',cpu:{history_ready:true,typical_percent:20,warning_threshold:60,critical_threshold:80,measurement_available:true,frozen:true}})});`);
    await d.run('loadTelegram()');
    assert.match(d.element('telegramCPU').textContent, /normal seviyesi: %20.0/);
    assert.match(d.element('telegramCPU').textContent, /Erken uyarı: %60.0/);
    assert.match(d.element('telegramCPU').textContent, /Referans sabit tutuluyor/);
});

test('dashboard text and chart axes stay at or above the 11px readability minimum', () => {
    const css = fs.readFileSync(path.join(__dirname, '../web/style.css'), 'utf8');
    const cssSizes = [...css.matchAll(/font-size:\s*([\d.]+)px/g)].map((match) => Number(match[1]));
    assert.ok(cssSizes.length > 0);
    assert.deepEqual(cssSizes.filter((size) => size < 11), []);
    const script = fs.readFileSync(path.join(__dirname, '../web/app.js'), 'utf8');
    const chartSizes = [...script.matchAll(/font:\s*\{[^}]*size:\s*([\d.]+)/g)].map((match) => Number(match[1]));
    assert.ok(chartSizes.length > 0);
    assert.deepEqual(chartSizes.filter((size) => size < 11), []);
});

function historyDashboard() {
    const d = dashboard();
    d.run(`
        let now = Date.parse('2026-01-01T12:00:00Z');
        Date = class extends Date { static now() { return now; } };
        const sampleAt = (ms, cpu_percent) => ({ts:new Date(ms).toISOString(), cpu_percent});
        document.getElementById('metricsChart').getContext = () => ({});
        class Chart {
            constructor(_, config) { Object.assign(this, config); }
            update() {}
        }
        let historyRows = [], requests = 0;
        apiFetch = async () => { requests++; return {ok:true, json:async () => historyRows}; };
    `);
    return d;
}

test('one hour keeps both readings per minute, drops duplicates and expires old samples', async () => {
    const d = historyDashboard();
    await d.run('loadHistory()');
    d.run(`for (let i=0; i<240; i++) {
        now += 30_000;
        const point = sampleAt(now, i%2 ? 97 : 10);
        appendLivePoint(point);
        appendLivePoint(point);
    }`);
    assert.equal(d.run('state.chart.data.labels.length'), 120);
    assert.equal(d.run('Math.max(...state.chart.data.datasets[0].data)'), 97);
    assert.equal(d.run('state.chart.data.labels[0]'), d.run('now - 3600000 + 30000'));
    assert.match(d.element('sampleCount').textContent, /120/);
});

test('raw samples replace overlapping ten-second history buckets in either response order', async () => {
    const d = historyDashboard();
    d.run('historyRows = [sampleAt(now-30000, 12), sampleAt(now, 17)]; now += 2100;');
    await d.run('loadHistory()');
    d.run(`appendLivePoint(sampleAt(now, 17));
        now += 30000;
        appendLivePoint({...sampleAt(now,0),unavailable:['cpu']});
        appendLivePoint({...sampleAt(now+1000,100),unavailable:['stale']});`);
    for (let i=0; i<2; i++) {
        assert.deepEqual(Array.from(d.run('state.chart.data.datasets[0].data')), [12, 17, null]);
        await d.run('loadHistory()');
    }
});

test('all windows trim by time, preserve missing values and refresh from history', async () => {
    for (const [range, hours, minutes] of [['1h',1,5],['6h',6,1],['24h',24,5],['7d',168,30]]) {
        const d = historyDashboard();
        d.run(`state.chartRange = '${range}';
            historyRows = [sampleAt(now-${hours}*3600000-1, 13), sampleAt(now-30000, 0),
                {...sampleAt(now, 0), unavailable:['cpu']}];`);
        await d.run('loadHistory()');
        assert.deepEqual(Array.from(d.run('state.chart.data.datasets[0].data')), [0,null], range);
        assert.equal(d.run('state.chart.options.scales.x.min'), d.run('now') - hours*3600000);
        d.run(`now += ${minutes}*60000; historyRows.push(sampleAt(now, 55));`);
        await d.run('refreshHistoryIfDue()');
        assert.equal(d.run('requests'), 2);
        assert.equal(d.run('state.chart.data.datasets[0].data.at(-1)'), 55);
    }
});

test('a slow history response cannot overwrite a newer range', async () => {
    const d = historyDashboard();
    d.run(`let resolveFirst;
        const normalFetch = apiFetch;
        apiFetch = () => new Promise(resolve => { resolveFirst = resolve; });
        const first = loadHistory();
        state.chartRange = '6h';
        historyRows = [sampleAt(now, 61)];
        apiFetch = normalFetch;`);
    await d.run('loadHistory()');
    await d.run('resolveFirst({ok:true, json:async () => [sampleAt(now, 97)]}); first');
    assert.deepEqual(Array.from(d.run('state.chart.data.datasets[0].data')), [61]);
});

test('a history outage shows an error and retries without losing live samples', async () => {
    const d = historyDashboard();
    d.run(`const normalFetch = apiFetch;
        console = {error() {}};
        apiFetch = async () => ({ok:false, status:503});`);
    await d.run('loadHistory()');
    assert.equal(d.element('chartEmpty').hidden, false);
    assert.match(d.element('chartEmpty').textContent, /unavailable/);
    d.run('appendLivePoint(sampleAt(now, 0));');
    assert.equal(d.element('chartEmpty').hidden, true);
    d.run('now += 30000; apiFetch = normalFetch; historyRows = [sampleAt(now, 10)]');
    await d.run('refreshHistoryIfDue()');
    assert.deepEqual(Array.from(d.run('state.chart.data.datasets[0].data')), [0,10]);
});
